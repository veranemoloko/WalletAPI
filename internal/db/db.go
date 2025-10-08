package db

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/lib/pq"
	"github.com/pressly/goose/v3"
	"github.com/veranemoloko/WalletAPI/internal/config"
)

// ConnectPool establishes a managed connection pool to PostgreSQL database
// Implements retry logic with configurable timeouts and connection limits
// Returns configured connection pool or error after max retry attempts
func ConnectPool(ctx context.Context, dsn string, logger *slog.Logger, cfg *config.Config) (*pgxpool.Pool, error) {
	timeout := time.After(30 * time.Second)
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	cfgPool, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to parse pgx config: %w", err)
	}

	cfgPool.MaxConns = int32(cfg.DBMaxOpenConns)
	cfgPool.MinConns = int32(cfg.DBMaxIdleConns)
	cfgPool.MaxConnLifetime = cfg.DBConnMaxLifetime
	cfgPool.MaxConnIdleTime = 5 * time.Minute

	for {
		select {
		case <-timeout:
			return nil, fmt.Errorf("timeout connecting to db: %w", err)
		case <-ticker.C:
			pool, err := pgxpool.NewWithConfig(ctx, cfgPool)
			if err != nil {
				logger.Warn("failed to create pgx pool, retrying...", "error", err)
				continue
			}

			if err = pool.Ping(ctx); err != nil {
				logger.Warn("database not ready, retrying...", "error", err)
				pool.Close()
				continue
			}

			logger.Info("connected to database")
			return pool, nil
		}
	}
}

// Migrate executes database schema migrations using Goose migration tool
// Returns error if migration fails or connection cannot be established
func Migrate(dsn, migrationsDir string, logger *slog.Logger) error {
	logger.Info("running database migrations", "dir", migrationsDir)

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		logger.Error("failed to open db for migrations", "error", err)
		return err
	}
	defer db.Close()

	if err := goose.Up(db, migrationsDir); err != nil {
		logger.Error("failed to run migrations", "error", err)
		return err
	}

	logger.Info("database migrations applied successfully")
	return nil
}
