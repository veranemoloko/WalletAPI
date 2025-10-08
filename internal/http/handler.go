package http

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/veranemoloko/WalletAPI/internal/metrics"
	"github.com/veranemoloko/WalletAPI/internal/repository"
	"github.com/veranemoloko/WalletAPI/internal/service"
)

type Handler struct {
	walletService service.WalletServiceInterface
	logger        *slog.Logger
}

// NewHandler creates new HTTP handler with wallet service and logger dependencies
func NewHandler(walletService service.WalletServiceInterface, logger *slog.Logger) *Handler {
	return &Handler{
		walletService: walletService,
		logger:        logger,
	}
}

type CreateWalletRequest struct {
	WalletID uuid.UUID `json:"walletId"`
	Balance  int64     `json:"balance"`
}

// HandleCreateWallet processes wallet creation requests with initial balance
// Validates request body and returns appropriate HTTP status codes
func (h *Handler) HandleCreateWallet(c *gin.Context) {
	var req CreateWalletRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.logger.Warn("invalid request body", "error", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	_, err := h.walletService.CreateWallet(c.Request.Context(), req.WalletID, req.Balance)
	if err != nil {
		if errors.Is(err, repository.ErrWalletAlreadyExists) {
			c.JSON(http.StatusConflict, gin.H{"error": "wallet already exists"})
			return
		}
		h.logger.Error("failed to create wallet", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"walletId": req.WalletID})
}

type WalletRequest struct {
	WalletID      uuid.UUID `json:"walletId"`
	OperationType string    `json:"operationType"`
	Amount        int64     `json:"amount"`
}

// HandleChangeBalance processes balance update operations using WAL architecture
// Accepts transactions into write-ahead log and returns 202 Accepted status
// Validates operation type and amount before queueing for processing
func (h *Handler) HandleChangeBalance(c *gin.Context) {
	var req WalletRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.logger.Warn("invalid request body", "error", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	if req.Amount <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "amount must be positive"})
		return
	}

	err := h.walletService.ChangeBalance(c.Request.Context(), req.WalletID, req.OperationType, req.Amount)
	if err != nil {
		h.logger.Error("ChangeBalance error", "error", err)

		switch {
		case errors.Is(err, service.ErrInvalidOperation):
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		case errors.Is(err, repository.ErrWalletNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		case errors.Is(err, repository.ErrInsufficientFunds):
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		}
		return
	}

	c.JSON(http.StatusAccepted, gin.H{
		"message":  "transaction accepted",
		"walletId": req.WalletID,
	})
}

// HandleGetBalance retrieves current wallet balance from Materialized View
// Returns real-time balance including pending transactions from WAL queue
func (h *Handler) HandleGetBalance(c *gin.Context) {
	idStr := c.Param("id")
	walletID, err := uuid.Parse(idStr)
	if err != nil {
		h.logger.Warn("invalid wallet ID", "id", idStr, "error", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid wallet ID"})
		return
	}

	balance, err := h.walletService.GetBalance(c.Request.Context(), walletID)
	if err != nil {
		if errors.Is(err, repository.ErrWalletNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "wallet not found"})
		} else {
			h.logger.Error("failed to get balance", "error", err, "walletId", walletID)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"walletId": walletID,
		"balance":  balance,
	})
}

// HandleHealth provides application health check endpoint
// Returns 200 OK when service is operational
func (h *Handler) HandleHealth(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// HandleMetrics exposes Prometheus metrics endpoint
// Serves collected metrics in standard Prometheus format
func (h *Handler) HandleMetrics(c *gin.Context) {
	promhttp.HandlerFor(metrics.PromRegistry(), promhttp.HandlerOpts{}).ServeHTTP(c.Writer, c.Request)
}
