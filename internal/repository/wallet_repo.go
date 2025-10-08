package repository

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/veranemoloko/WalletAPI/internal/model"
)

var (
	ErrWalletNotFound      = errors.New("wallet not found")
	ErrInsufficientFunds   = errors.New("insufficient funds")
	ErrWalletAlreadyExists = errors.New("wallet already exists")
)

type WalletRepoInterface interface {
	CreateWallet(ctx context.Context, wallet *model.Wallet) error
	ChangeBalance(ctx context.Context, walletID uuid.UUID, delta int64) error
	GetCurrentBalance(ctx context.Context, walletID uuid.UUID) (int64, error)

	AddTransaction(ctx context.Context, walletID uuid.UUID, operationType string, amount int64) error
	GetUnprocessedTransactions(ctx context.Context, limit int) ([]model.Transaction, error)
	MarkTransactionsProcessed(ctx context.Context, ids []int64) error
}

type WalletRepo struct {
	Pool   *pgxpool.Pool
	Logger *slog.Logger
}

// NewWalletRepo creates new wallet repository with database connection pool
func NewWalletRepo(pool *pgxpool.Pool, logger *slog.Logger) WalletRepoInterface {
	return &WalletRepo{Pool: pool, Logger: logger}
}

// GetBalance retrieves base wallet balance from main wallets table
// Does not include pending transactions from WAL queue
func (r *WalletRepo) GetBalance(ctx context.Context, walletID uuid.UUID) (int64, error) {
	var balance int64
	err := r.Pool.QueryRow(ctx, `
		SELECT balance FROM wallets WHERE wallet_id = $1
	`, walletID).Scan(&balance)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, ErrWalletNotFound
		}
		return 0, err
	}
	return balance, nil
}

// CreateWallet inserts new wallet with initial balance
// Uses ON CONFLICT to handle duplicate wallet IDs gracefully
func (r *WalletRepo) CreateWallet(ctx context.Context, wallet *model.Wallet) error {
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO wallets (wallet_id, balance)
		VALUES ($1, $2)
		ON CONFLICT (wallet_id) DO NOTHING
	`, wallet.WalletID, wallet.Balance)
	if err != nil {
		return err
	}
	return nil
}

// ChangeBalance updates wallet balance with atomic increment operation
// Enforces balance constraint at database level using CHECK constraint
func (r *WalletRepo) ChangeBalance(ctx context.Context, walletID uuid.UUID, delta int64) error {
	res, err := r.Pool.Exec(ctx, `
		UPDATE wallets
		SET balance = balance + $1
		WHERE wallet_id = $2
	`, delta, walletID)

	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23514" {
			return ErrInsufficientFunds
		}
		return err
	}

	if res.RowsAffected() == 0 {
		return ErrWalletNotFound
	}

	return nil
}

// AddTransaction writes transaction to Write-Ahead Log (WAL) with retry logic
// Implements 3 retry attempts with exponential backoff for reliability
func (r *WalletRepo) AddTransaction(ctx context.Context, walletID uuid.UUID, operationType string, amount int64) error {
	_, err := r.GetBalance(ctx, walletID)
	if err != nil {
		if errors.Is(err, ErrWalletNotFound) {
			return ErrWalletNotFound
		}
	}

	writeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var lastErr error
	for i := 0; i < 3; i++ {
		_, err := r.Pool.Exec(writeCtx, ` 
            INSERT INTO wallet_transactions (wallet_id, operation_type, amount)
            VALUES ($1, $2, $3)
        `, walletID, operationType, amount)

		if err == nil {
			return nil
		}

		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}

		lastErr = err
		r.Logger.Warn("retrying WAL insert", "attempt", i+1, "error", err)

		select {
		case <-writeCtx.Done():
			return writeCtx.Err()
		case <-time.After(time.Duration(i) * 100 * time.Millisecond):
		}
	}

	r.Logger.Error("failed to add transaction to WAL after retries",
		"error", lastErr, "walletId", walletID)
	return lastErr
}

// GetUnprocessedTransactions retrieves pending transactions from WAL queue
// Returns transactions ordered by creation time for FIFO processing
func (r *WalletRepo) GetUnprocessedTransactions(ctx context.Context, limit int) ([]model.Transaction, error) {
	rows, err := r.Pool.Query(ctx, `
        SELECT id, wallet_id, operation_type, amount, created_at, processed
        FROM wallet_transactions 
        WHERE processed = false 
        ORDER BY created_at 
        LIMIT $1
    `, limit)

	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var transactions []model.Transaction
	for rows.Next() {
		var t model.Transaction
		err := rows.Scan(&t.ID, &t.WalletID, &t.OperationType, &t.Amount, &t.CreatedAt, &t.Processed)
		if err != nil {
			return nil, err
		}
		transactions = append(transactions, t)
	}

	return transactions, nil
}

// MarkTransactionsProcessed updates transaction status to processed in batch
// Efficiently marks multiple transactions using PostgreSQL ANY operator
func (r *WalletRepo) MarkTransactionsProcessed(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}

	_, err := r.Pool.Exec(ctx, `
        UPDATE wallet_transactions 
        SET processed = true 
        WHERE id = ANY($1)
    `, ids)

	return err
}

// GetCurrentBalance retrieves real-time balance from Materialized View
// Includes both base balance and pending transactions from WAL queue
func (r *WalletRepo) GetCurrentBalance(ctx context.Context, walletID uuid.UUID) (int64, error) {
	var currentBalance int64
	err := r.Pool.QueryRow(ctx, `
        SELECT current_balance FROM wallet_current_balance WHERE wallet_id = $1
    `, walletID).Scan(&currentBalance)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, ErrWalletNotFound
		}
		return 0, err
	}
	return currentBalance, nil
}
