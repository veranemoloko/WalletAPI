package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"log/slog"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	h "github.com/veranemoloko/WalletAPI/internal/http"
	"github.com/veranemoloko/WalletAPI/internal/model"
	"github.com/veranemoloko/WalletAPI/internal/repository"
	"github.com/veranemoloko/WalletAPI/internal/service"
)

type MockWalletService struct {
	mock.Mock
}

func (m *MockWalletService) ChangeBalance(ctx context.Context, walletID uuid.UUID, opType string, amount int64) error {
	args := m.Called(ctx, walletID, opType, amount)
	return args.Error(0)
}

func (m *MockWalletService) GetBalance(ctx context.Context, walletID uuid.UUID) (int64, error) {
	args := m.Called(ctx, walletID)
	if args.Get(0) == nil {
		return 0, args.Error(1)
	}
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockWalletService) CreateWallet(ctx context.Context, walletID uuid.UUID, initialBalance int64) (*model.Wallet, error) {
	args := m.Called(ctx, walletID, initialBalance)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Wallet), args.Error(1)
}

func newTestHandler(mockService *MockWalletService) *h.Handler {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		AddSource: false,
		Level:     slog.LevelDebug,
	}))
	return h.NewHandler(mockService, logger)
}

func TestHandleChangeBalance(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mockService := new(MockWalletService)
	handler := newTestHandler(mockService)

	router := gin.New()
	router.POST("/api/v1/wallet", handler.HandleChangeBalance)

	walletID := uuid.New()
	reqBody := h.WalletRequest{
		WalletID:      walletID,
		OperationType: "DEPOSIT",
		Amount:        1000,
	}
	body, _ := json.Marshal(reqBody)

	mockService.On("ChangeBalance", mock.Anything, walletID, "DEPOSIT", int64(1000)).
		Return(nil)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/wallet", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusAccepted, w.Code)
	assert.Contains(t, w.Body.String(), `"message":"transaction accepted"`)
	mockService.AssertExpectations(t)
}

func TestHandleChangeBalance_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mockService := new(MockWalletService)
	handler := newTestHandler(mockService)

	router := gin.New()
	router.POST("/api/v1/wallet", handler.HandleChangeBalance)

	walletID := uuid.New()
	reqBody := h.WalletRequest{
		WalletID:      walletID,
		OperationType: "WITHDRAW",
		Amount:        500,
	}
	body, _ := json.Marshal(reqBody)

	mockService.On("ChangeBalance", mock.Anything, walletID, "WITHDRAW", int64(500)).
		Return(service.ErrInvalidOperation)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/wallet", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "error")
	mockService.AssertExpectations(t)
}

func TestHandleGetBalance(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mockService := new(MockWalletService)
	handler := newTestHandler(mockService)

	router := gin.New()
	router.GET("/api/v1/wallets/:id", handler.HandleGetBalance)

	walletID := uuid.New()
	mockService.On("GetBalance", mock.Anything, walletID).
		Return(int64(1500), nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/wallets/"+walletID.String(), nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"balance":1500`)
	mockService.AssertExpectations(t)
}
func TestHandleHealth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := newTestHandler(nil)

	router := gin.New()
	router.GET("/healthz", handler.HandleHealth)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"status":"ok"`)
}

func TestHandleChangeBalance_InvalidJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mockService := new(MockWalletService)
	handler := newTestHandler(mockService)

	router := gin.New()
	router.POST("/api/v1/wallet", handler.HandleChangeBalance)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/wallet", bytes.NewBufferString("{invalid json}"))
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "invalid request")
}

func TestHandleGetBalance_InvalidID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mockService := new(MockWalletService)
	handler := newTestHandler(mockService)

	router := gin.New()
	router.GET("/api/v1/wallets/:id", handler.HandleGetBalance)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/wallets/not-a-uuid", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "invalid wallet ID")
}

func TestHandleGetBalance_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mockService := new(MockWalletService)
	handler := newTestHandler(mockService)

	router := gin.New()
	router.GET("/api/v1/wallets/:id", handler.HandleGetBalance)

	walletID := uuid.New()
	mockService.On("GetBalance", mock.Anything, walletID).Return(int64(0), assert.AnError)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/wallets/"+walletID.String(), nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Contains(t, w.Body.String(), "error")
	mockService.AssertExpectations(t)
}

func TestHandleChangeBalance_WalletNotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mockService := new(MockWalletService)
	handler := newTestHandler(mockService)

	router := gin.New()
	router.POST("/api/v1/wallet", handler.HandleChangeBalance)

	walletID := uuid.New()
	reqBody := h.WalletRequest{
		WalletID:      walletID,
		OperationType: "DEPOSIT",
		Amount:        500,
	}
	body, _ := json.Marshal(reqBody)

	mockService.On("ChangeBalance", mock.Anything, walletID, "DEPOSIT", int64(500)).
		Return(repository.ErrWalletNotFound)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/wallet", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Contains(t, w.Body.String(), "wallet not found")
	mockService.AssertExpectations(t)
}

func TestHandleChangeBalance_InsufficientFunds(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mockService := new(MockWalletService)
	handler := newTestHandler(mockService)

	router := gin.New()
	router.POST("/api/v1/wallet", handler.HandleChangeBalance)

	walletID := uuid.New()
	reqBody := h.WalletRequest{
		WalletID:      walletID,
		OperationType: "WITHDRAW",
		Amount:        500,
	}
	body, _ := json.Marshal(reqBody)

	mockService.On("ChangeBalance", mock.Anything, walletID, "WITHDRAW", int64(500)).
		Return(repository.ErrInsufficientFunds)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/wallet", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "insufficient funds")
	mockService.AssertExpectations(t)
}
