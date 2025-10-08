package worker

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/veranemoloko/WalletAPI/internal/model"
	"github.com/veranemoloko/WalletAPI/internal/repository"
)

type WALWorker struct {
	repo         repository.WalletRepoInterface
	logger       *slog.Logger
	batchSize    int
	pollInterval time.Duration
}

// NewWALWorker creates worker for processing Write-Ahead Log transactions
// Configures batch processing with customizable size and polling interval
func NewWALWorker(repo repository.WalletRepoInterface, logger *slog.Logger) *WALWorker {
	return &WALWorker{
		repo:         repo,
		logger:       logger,
		batchSize:    100,
		pollInterval: 100 * time.Millisecond,
	}
}

// Start begins background processing of WAL transactions
// Runs continuous loop to process pending transactions from queue
func (w *WALWorker) Start(ctx context.Context) {
	go w.processLoop(ctx)
}

// processLoop implements main worker loop with configurable polling
// Processes transaction batches until context cancellation
func (w *WALWorker) processLoop(ctx context.Context) {
	ticker := time.NewTicker(w.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			w.logger.Info("WAL worker stopped")
			return
		case <-ticker.C:
			w.processBatch(ctx)
		}
	}
}

// processBatch retrieves and processes batch of unprocessed transactions
// Groups transactions by wallet for efficient batch updates
func (w *WALWorker) processBatch(ctx context.Context) {
	transactions, err := w.repo.GetUnprocessedTransactions(ctx, w.batchSize)
	if err != nil {
		w.logger.Error("failed to get unprocessed transactions", "error", err)
		return
	}

	if len(transactions) == 0 {
		return
	}

	walletUpdates := make(map[uuid.UUID]int64)
	transactionGroups := make(map[uuid.UUID][]int64)

	for _, tx := range transactions {
		var delta int64
		switch tx.OperationType {
		case "DEPOSIT":
			delta = tx.Amount
		case "WITHDRAW":
			delta = -tx.Amount
		default:
			w.logger.Warn("unknown operation type", "type", tx.OperationType, "txId", tx.ID)
			continue
		}

		walletUpdates[tx.WalletID] += delta
		transactionGroups[tx.WalletID] = append(transactionGroups[tx.WalletID], tx.ID)
	}

	for walletID, delta := range walletUpdates {
		txIDs := transactionGroups[walletID]

		err := w.repo.ChangeBalance(ctx, walletID, delta)
		if err != nil {
			w.logger.Error("failed to update wallet balance",
				"walletId", walletID, "delta", delta, "error", err)

			if errors.Is(err, repository.ErrInsufficientFunds) {
				w.handleInsufficientFunds(ctx, walletID, txIDs, transactions)
			}
			continue
		}

		err = w.repo.MarkTransactionsProcessed(ctx, txIDs)
		if err != nil {
			w.logger.Error("failed to mark transactions as processed",
				"walletId", walletID, "error", err)
		}

		w.logger.Debug("processed wallet transactions",
			"walletId", walletID, "txCount", len(txIDs), "totalDelta", delta)
	}
}

// handleInsufficientFunds manages partial transaction processing
// Applies deposits while postponing withdrawals that exceed balance
func (w *WALWorker) handleInsufficientFunds(ctx context.Context, walletID uuid.UUID, txIDs []int64, allTransactions []model.Transaction) {
	var problematicWithdrawIDs []int64
	var depositIDs []int64

	for _, txID := range txIDs {
		for _, tx := range allTransactions {
			if tx.ID == txID {
				if tx.OperationType == "WITHDRAW" {
					problematicWithdrawIDs = append(problematicWithdrawIDs, txID)
				} else {
					depositIDs = append(depositIDs, txID)
				}
				break
			}
		}
	}

	if len(depositIDs) > 0 {
		var totalDeposit int64
		for _, tx := range allTransactions {
			for _, depositID := range depositIDs {
				if tx.ID == depositID && tx.OperationType == "DEPOSIT" {
					totalDeposit += tx.Amount
				}
			}
		}

		err := w.repo.ChangeBalance(ctx, walletID, totalDeposit)
		if err != nil {
			w.logger.Error("failed to apply deposits after insufficient funds",
				"walletId", walletID, "error", err)
			return
		}

		err = w.repo.MarkTransactionsProcessed(ctx, depositIDs)
		if err != nil {
			w.logger.Error("failed to mark deposits as processed", "error", err)
		}

		w.logger.Warn("applied only deposits due to insufficient funds",
			"walletId", walletID, "depositAmount", totalDeposit, "failedWithdraws", len(problematicWithdrawIDs))
	}

	w.logger.Warn("withdraw transactions postponed due to insufficient funds",
		"walletId", walletID, "count", len(problematicWithdrawIDs))
}
