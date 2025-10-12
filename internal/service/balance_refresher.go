package service

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type BalanceRefresher struct {
	db *pgxpool.Pool
}

// NewBalanceRefresher creates service for maintaining Materialized View freshness
func NewBalanceRefresher(db *pgxpool.Pool) *BalanceRefresher {
	return &BalanceRefresher{
		db: db,
	}
}

// Start begins background goroutine for periodic Materialized View updates
// Runs every second to ensure balance data includes latest transactions
func (r *BalanceRefresher) Start(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				r.refreshBalanceView(ctx)
			case <-ctx.Done():
				slog.Info("Balance refresher stopped")
				return
			}
		}
	}()
}

// refreshBalanceView executes Materialized View refresh with CONCURRENTLY option
// Allows reads to continue during refresh without blocking database operations
func (r *BalanceRefresher) refreshBalanceView(ctx context.Context) {
	_, err := r.db.Exec(ctx, "REFRESH MATERIALIZED VIEW CONCURRENTLY wallet_current_balance")
	if err != nil {
		slog.Error("Failed to refresh balance view", "error", err)
	} else {
		slog.Debug("Balance view refreshed successfully")
	}
}
