package service

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/veranemoloko/WalletAPI/internal/model"
	"github.com/veranemoloko/WalletAPI/internal/repository"
)

const (
	OpDeposit  = "DEPOSIT"
	OpWithdraw = "WITHDRAW"
)

var (
	ErrInvalidOperation  = errors.New("invalid operation type")
	ErrInsufficientFunds = repository.ErrInsufficientFunds
	ErrWalletNotFound    = repository.ErrWalletNotFound
)

type WalletServiceInterface interface {
	CreateWallet(ctx context.Context, walletID uuid.UUID, initialBalance int64) (*model.Wallet, error)
	ChangeBalance(ctx context.Context, walletID uuid.UUID, opType string, amount int64) error
	GetBalance(ctx context.Context, walletID uuid.UUID) (int64, error)
}

type WalletService struct {
	repo repository.WalletRepoInterface
}

// NewWalletService creates business logic layer for wallet operations
func NewWalletService(r repository.WalletRepoInterface) WalletServiceInterface {
	return &WalletService{repo: r}
}

// CreateWallet validates and creates new wallet with initial balance
// Enforces business rules like non-negative initial balance
func (s *WalletService) CreateWallet(ctx context.Context, walletID uuid.UUID, initialBalance int64) (*model.Wallet, error) {
	if initialBalance < 0 {
		return nil, errors.New("initial balance cannot be negative")
	}

	wallet := &model.Wallet{
		WalletID: walletID,
		Balance:  initialBalance,
	}
	err := s.repo.CreateWallet(ctx, wallet)
	if err != nil {
		if errors.Is(err, repository.ErrWalletAlreadyExists) {
			return nil, repository.ErrWalletAlreadyExists
		}
		return nil, err
	}
	return wallet, nil
}

// ChangeBalance processes balance operations using WAL architecture
// Validates operation type and amount before queuing transaction
func (s *WalletService) ChangeBalance(ctx context.Context, walletID uuid.UUID, opType string, amount int64) error {
	if amount <= 0 {
		return errors.New("amount must be positive")
	}

	switch opType {
	case OpDeposit, OpWithdraw:
	default:
		return ErrInvalidOperation
	}

	err := s.repo.AddTransaction(ctx, walletID, opType, amount)
	if err != nil {
		return err
	}

	return nil
}

// GetBalance retrieves current balance including pending transactions
// Uses Materialized View for real-time balance calculation
func (s *WalletService) GetBalance(ctx context.Context, walletID uuid.UUID) (int64, error) {
	return s.repo.GetCurrentBalance(ctx, walletID)
}
