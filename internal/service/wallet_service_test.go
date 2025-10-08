package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/veranemoloko/WalletAPI/internal/model"
	"github.com/veranemoloko/WalletAPI/internal/service"
)

type MockWalletRepo struct {
	mock.Mock
}

// ИСПРАВЛЕНО: Добавляем методы WAL архитектуры

func (m *MockWalletRepo) GetBalance(ctx context.Context, walletID uuid.UUID) (int64, error) {
	args := m.Called(ctx, walletID)
	return args.Get(0).(int64), args.Error(1)
}

// НОВЫЙ МЕТОД: Для Materialized View
func (m *MockWalletRepo) GetCurrentBalance(ctx context.Context, walletID uuid.UUID) (int64, error) {
	args := m.Called(ctx, walletID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockWalletRepo) CreateWallet(ctx context.Context, wallet *model.Wallet) error {
	args := m.Called(ctx, wallet)
	return args.Error(0)
}

// НОВЫЕ МЕТОДЫ WAL:
func (m *MockWalletRepo) AddTransaction(ctx context.Context, walletID uuid.UUID, operationType string, amount int64) error {
	args := m.Called(ctx, walletID, operationType, amount)
	return args.Error(0)
}

func (m *MockWalletRepo) GetUnprocessedTransactions(ctx context.Context, limit int) ([]model.Transaction, error) {
	args := m.Called(ctx, limit)
	return args.Get(0).([]model.Transaction), args.Error(1)
}

func (m *MockWalletRepo) MarkTransactionsProcessed(ctx context.Context, ids []int64) error {
	args := m.Called(ctx, ids)
	return args.Error(0)
}

func (m *MockWalletRepo) ChangeBalance(ctx context.Context, walletID uuid.UUID, delta int64) error {
	args := m.Called(ctx, walletID, delta)
	return args.Error(0)
}

// УБРАНЫ старые методы:
// - UpdateBalance
// - ChangeBalanceTx

func TestWalletService_ChangeBalance(t *testing.T) {
	walletID := uuid.New()

	t.Run("DEPOSIT", func(t *testing.T) {
		mockRepo := new(MockWalletRepo)
		svc := service.NewWalletService(mockRepo)

		// ИСПРАВЛЕНО: Теперь ожидаем вызов AddTransaction вместо ChangeBalanceTx
		mockRepo.On("AddTransaction", mock.Anything, walletID, "DEPOSIT", int64(500)).
			Return(nil)

		err := svc.ChangeBalance(context.Background(), walletID, "DEPOSIT", 500)
		assert.NoError(t, err)

		mockRepo.AssertCalled(t, "AddTransaction", mock.Anything, walletID, "DEPOSIT", int64(500))
	})

	t.Run("WITHDRAW", func(t *testing.T) {
		mockRepo := new(MockWalletRepo)
		svc := service.NewWalletService(mockRepo)

		// ИСПРАВЛЕНО: Для WITHDRAW тоже используем AddTransaction
		mockRepo.On("AddTransaction", mock.Anything, walletID, "WITHDRAW", int64(500)).
			Return(nil)

		err := svc.ChangeBalance(context.Background(), walletID, "WITHDRAW", 500)
		assert.NoError(t, err)

		mockRepo.AssertCalled(t, "AddTransaction", mock.Anything, walletID, "WITHDRAW", int64(500))
	})
}

func TestWalletService_ChangeBalance_Errors(t *testing.T) {
	walletID := uuid.New()

	t.Run("WITHDRAW with error", func(t *testing.T) {
		mockRepo := new(MockWalletRepo)
		svc := service.NewWalletService(mockRepo)

		// ИСПРАВЛЕНО: AddTransaction возвращает ошибку
		mockRepo.On("AddTransaction", mock.Anything, walletID, "WITHDRAW", int64(500)).
			Return(errors.New("wallet not found"))

		err := svc.ChangeBalance(context.Background(), walletID, "WITHDRAW", 500)
		assert.Error(t, err)
		assert.Equal(t, "wallet not found", err.Error())
	})

	t.Run("INVALID operation type", func(t *testing.T) {
		mockRepo := new(MockWalletRepo)
		svc := service.NewWalletService(mockRepo)

		// Этот тест остается без изменений - валидация в сервисе
		err := svc.ChangeBalance(context.Background(), walletID, "TRANSFER", 500)
		assert.Error(t, err)
		assert.Equal(t, "invalid operation type", err.Error())

		// Убеждаемся что AddTransaction не вызывался
		mockRepo.AssertNotCalled(t, "AddTransaction")
	})

	t.Run("Negative amount", func(t *testing.T) {
		mockRepo := new(MockWalletRepo)
		svc := service.NewWalletService(mockRepo)

		err := svc.ChangeBalance(context.Background(), walletID, "DEPOSIT", -100)
		assert.Error(t, err)
		assert.Equal(t, "amount must be positive", err.Error())

		mockRepo.AssertNotCalled(t, "AddTransaction")
	})
}

func TestWalletService_GetBalance(t *testing.T) {
	mockRepo := new(MockWalletRepo)
	svc := service.NewWalletService(mockRepo)
	walletID := uuid.New()

	// ИСПРАВЛЕНО: Теперь сервис использует GetCurrentBalance (Materialized View)
	mockRepo.On("GetCurrentBalance", mock.Anything, walletID).Return(int64(2000), nil)
	balance, err := svc.GetBalance(context.Background(), walletID)

	assert.NoError(t, err)
	assert.Equal(t, int64(2000), balance)
	mockRepo.AssertCalled(t, "GetCurrentBalance", mock.Anything, walletID)
}

// НОВЫЙ ТЕСТ: Проверяем создание кошелька
func TestWalletService_CreateWallet(t *testing.T) {
	mockRepo := new(MockWalletRepo)
	svc := service.NewWalletService(mockRepo)
	walletID := uuid.New()

	mockRepo.On("CreateWallet", mock.Anything, mock.AnythingOfType("*model.Wallet")).
		Return(nil)

	wallet, err := svc.CreateWallet(context.Background(), walletID, 1000)
	assert.NoError(t, err)
	assert.Equal(t, walletID, wallet.WalletID)
	assert.Equal(t, int64(1000), wallet.Balance)

	mockRepo.AssertCalled(t, "CreateWallet", mock.Anything, mock.AnythingOfType("*model.Wallet"))
}
