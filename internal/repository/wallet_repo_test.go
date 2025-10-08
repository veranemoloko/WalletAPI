package repository_test

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"github.com/veranemoloko/WalletAPI/internal/model"
	"github.com/veranemoloko/WalletAPI/internal/repository"
)

func TestMain(m *testing.M) {
	if os.Getenv("XDG_RUNTIME_DIR") == "" {
		os.Setenv("XDG_RUNTIME_DIR", "/tmp")
	}
	os.Exit(m.Run())
}

func setupPostgresContainer(t *testing.T) (testcontainers.Container, *pgxpool.Pool, context.Context) {
	ctx := context.Background()

	req := testcontainers.ContainerRequest{
		Image:        "postgres:15-alpine",
		ExposedPorts: []string{"5432/tcp"},
		Env: map[string]string{
			"POSTGRES_PASSWORD": "secret",
			"POSTGRES_USER":     "user",
			"POSTGRES_DB":       "testdb",
		},
		WaitingFor: wait.ForListeningPort("5432/tcp"),
	}

	postgresC, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: req,
		Started:          true,
	})
	if err != nil {
		t.Fatal(err)
	}

	host, _ := postgresC.Host(ctx)
	port, _ := postgresC.MappedPort(ctx, "5432")

	dsn := fmt.Sprintf("postgres://user:secret@%s:%s/testdb?sslmode=disable", host, port.Port())
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}

	_, err = pool.Exec(ctx, `
		CREATE TABLE wallets (
			wallet_id UUID PRIMARY KEY,
			balance BIGINT NOT NULL
		);
		
		CREATE TABLE wallet_transactions (
			id BIGSERIAL PRIMARY KEY,
			wallet_id UUID NOT NULL,
			operation_type VARCHAR(10) NOT NULL,
			amount BIGINT NOT NULL,
			created_at TIMESTAMP NOT NULL DEFAULT NOW(),
			processed BOOLEAN NOT NULL DEFAULT FALSE
		);
		
		CREATE MATERIALIZED VIEW wallet_current_balance AS
		SELECT 
			w.wallet_id,
			w.balance + COALESCE(SUM(t.amount), 0) as current_balance
		FROM wallets w
		LEFT JOIN wallet_transactions t ON 
			t.wallet_id = w.wallet_id AND t.processed = false
		GROUP BY w.wallet_id, w.balance;
	`)
	if err != nil {
		t.Fatal(err)
	}

	return postgresC, pool, ctx
}

func TestWalletRepo_Integration(t *testing.T) {
	postgresC, pool, ctx := setupPostgresContainer(t)
	defer pool.Close()
	defer func() {
		if err := postgresC.Terminate(ctx); err != nil {
			t.Fatalf("failed to terminate container: %v", err)
		}
	}()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{}))
	repo := repository.NewWalletRepo(pool, logger)
	walletID := uuid.New()

	wallet := &model.Wallet{
		WalletID: walletID,
		Balance:  1000,
	}
	err := repo.CreateWallet(ctx, wallet)
	assert.NoError(t, err)

	_, err = pool.Exec(ctx, "REFRESH MATERIALIZED VIEW wallet_current_balance")
	assert.NoError(t, err)

	balance, err := repo.GetCurrentBalance(ctx, walletID)
	assert.NoError(t, err)
	assert.Equal(t, int64(1000), balance)

	err = repo.AddTransaction(ctx, walletID, "DEPOSIT", 500)
	assert.NoError(t, err)

	transactions, err := repo.GetUnprocessedTransactions(ctx, 10)
	assert.NoError(t, err)
	assert.Len(t, transactions, 1)
	assert.Equal(t, walletID, transactions[0].WalletID)
	assert.Equal(t, int64(500), transactions[0].Amount)

	err = repo.MarkTransactionsProcessed(ctx, []int64{transactions[0].ID})
	assert.NoError(t, err)

	_, err = pool.Exec(ctx, "UPDATE wallets SET balance = balance + $1 WHERE wallet_id = $2", 500, walletID)
	assert.NoError(t, err)

	_, err = pool.Exec(ctx, "REFRESH MATERIALIZED VIEW wallet_current_balance")
	assert.NoError(t, err)

	balance, err = repo.GetCurrentBalance(ctx, walletID)
	assert.NoError(t, err)
	assert.Equal(t, int64(1500), balance)
}

func TestWalletRepo_ParallelTransactions(t *testing.T) {
	postgresC, pool, ctx := setupPostgresContainer(t)
	defer pool.Close()
	defer func() {
		if err := postgresC.Terminate(ctx); err != nil {
			t.Fatalf("failed to terminate container: %v", err)
		}
	}()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{}))
	repo := repository.NewWalletRepo(pool, logger)

	wallets := make([]uuid.UUID, 3)
	initialBalance := int64(1000)
	for i := 0; i < 3; i++ {
		wallets[i] = uuid.New()
		wallet := &model.Wallet{
			WalletID: wallets[i],
			Balance:  initialBalance,
		}
		err := repo.CreateWallet(ctx, wallet)
		assert.NoError(t, err)
	}

	_, err := pool.Exec(ctx, "REFRESH MATERIALIZED VIEW wallet_current_balance")
	assert.NoError(t, err)

	var wg sync.WaitGroup
	var mu sync.Mutex
	var errorsList []error

	ops := []struct {
		wallet int
		opType string
		amount int64
	}{
		{0, "DEPOSIT", 500},
		{1, "WITHDRAW", 300},
		{2, "DEPOSIT", 700},
		{0, "WITHDRAW", 200},
		{1, "DEPOSIT", 400},
		{2, "WITHDRAW", 2000},
	}

	for _, op := range ops {
		wg.Add(1)
		go func(op struct {
			wallet int
			opType string
			amount int64
		}) {
			defer wg.Done()
			err := repo.AddTransaction(ctx, wallets[op.wallet], op.opType, op.amount)
			if err != nil {
				mu.Lock()
				errorsList = append(errorsList, err)
				mu.Unlock()
			}
		}(op)
	}

	wg.Wait()

	transactions, err := repo.GetUnprocessedTransactions(ctx, 20)
	assert.NoError(t, err)
	assert.Len(t, transactions, 6)

	for _, walletID := range wallets {
		balance, err := repo.GetCurrentBalance(ctx, walletID)
		assert.NoError(t, err)
		assert.Equal(t, initialBalance, balance)
	}

	assert.Len(t, errorsList, 0)
}
