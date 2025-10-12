package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/veranemoloko/WalletAPI/internal/model"
	"github.com/veranemoloko/WalletAPI/internal/repository"
)

type WALWorker struct {
	repo         repository.WalletRepoInterface
	batchSize    int
	pollInterval time.Duration
}

// NewWALWorker creates worker for processing Write-Ahead Log transactions
// Configures batch processing with customizable size and polling interval
func NewWALWorker(repo repository.WalletRepoInterface) *WALWorker {
	return &WALWorker{
		repo:         repo,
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
			slog.Info("WAL worker stopped")
			return
		case <-ticker.C:
			w.processBatch(ctx)
		}
	}
}

// Groups transactions by wallet for efficient batch updates
func (w *WALWorker) processBatch(ctx context.Context) {
	transactions, err := w.repo.GetUnprocessedTransactions(ctx, w.batchSize)
	if err != nil {
		slog.Error("failed to get unprocessed transactions", "error", err)
		return
	}

	if len(transactions) == 0 {
		return
	}

	walletUpdates := make(map[uuid.UUID]int64)
	transactionGroups := make(map[uuid.UUID][]int64)

	for _, tx := range transactions {
		var delta int64
		switch op := tx.OperationType; op {
		case "DEPOSIT":
			delta = tx.Amount
		case "WITHDRAW":
			delta = -tx.Amount
		default:
			slog.Warn("unknown operation type", "type", op, "txId", tx.ID)
			continue
		}

		walletUpdates[tx.WalletID] += delta
		transactionGroups[tx.WalletID] = append(transactionGroups[tx.WalletID], tx.ID)
	}

	for walletID, delta := range walletUpdates {
		txIDs := transactionGroups[walletID]

		err := w.repo.ChangeBalance(ctx, walletID, delta)
		if err != nil {
			slog.Error("failed to update wallet balance",
				"walletId", walletID, "delta", delta, "error", err)

			if errors.Is(err, repository.ErrInsufficientFunds) {
				if handleErr := w.handleInsufficientFunds(ctx, walletID, txIDs, transactions); handleErr != nil {
					slog.Error("failed to handle insufficient funds", "error", handleErr)
				}
			}
			continue
		}

		err = w.repo.MarkTransactionsProcessed(ctx, txIDs)
		if err != nil {
			slog.Error("failed to mark transactions as processed",
				"walletId", walletID, "error", err)
		}

		slog.Debug("processed wallet transactions",
			"walletId", walletID, "txCount", len(txIDs), "totalDelta", delta)
	}
}

// handleInsufficientFunds manages failed transactions due to insufficient funds
// Marks all transactions as processed and logs about withdrawal failures
func (w *WALWorker) handleInsufficientFunds(ctx context.Context, walletID uuid.UUID, txIDs []int64, transactions []model.Transaction) error {
	txMap := make(map[int64]model.Transaction, len(transactions))
	for _, tx := range transactions {
		txMap[tx.ID] = tx
	}

	var failedWithdrawIDs []int64
	var totalDeposit int64

	for _, txID := range txIDs {
		tx, exists := txMap[txID]
		if !exists {
			continue
		}

		switch op := tx.OperationType; op {
		case "WITHDRAW":
			failedWithdrawIDs = append(failedWithdrawIDs, txID)
		case "DEPOSIT":
			totalDeposit += tx.Amount
		default:
			slog.Warn("unexpected operation type in insufficient funds handling",
				"type", op, "txId", txID)
		}
	}

	if totalDeposit > 0 {
		if err := w.repo.ChangeBalance(ctx, walletID, totalDeposit); err != nil {
			return fmt.Errorf("apply deposits: %w", err)
		}
	}

	if err := w.repo.MarkTransactionsProcessed(ctx, txIDs); err != nil {
		return fmt.Errorf("mark transactions processed: %w", err)
	}

	if len(failedWithdrawIDs) > 0 {
		slog.Warn("withdraw transactions failed due to insufficient funds",
			"walletId", walletID, "count", len(failedWithdrawIDs), "txIDs", failedWithdrawIDs)
	}

	return nil
}
