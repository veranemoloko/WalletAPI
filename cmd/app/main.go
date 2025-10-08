package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/veranemoloko/WalletAPI/internal/config"
	"github.com/veranemoloko/WalletAPI/internal/db"
	apphttp "github.com/veranemoloko/WalletAPI/internal/http"
	"github.com/veranemoloko/WalletAPI/internal/metrics"
	"github.com/veranemoloko/WalletAPI/internal/repository"
	"github.com/veranemoloko/WalletAPI/internal/service"
	"github.com/veranemoloko/WalletAPI/internal/worker"
)

func main() {
	cfg, err := config.Load("config.env")
	if err != nil {
		panic(err)
	}

	logger := newLogger(cfg.LogLevel)
	slog.SetDefault(logger)

	if err := db.Migrate(cfg.DatabaseURL, cfg.MigrationsDir, logger); err != nil {
		logger.Error("migration failed", "error", err)
		os.Exit(1)
	}

	ctx := context.Background()
	pool, err := db.ConnectPool(ctx, cfg.DatabaseURL, logger, cfg)
	if err != nil {
		os.Exit(1)
	}
	defer pool.Close()

	walletRepo := repository.NewWalletRepo(pool, logger)
	walletService := service.NewWalletService(walletRepo)
	handler := apphttp.NewHandler(walletService, logger)

	walWorker := worker.NewWALWorker(walletRepo, logger)
	walWorker.Start(ctx)

	balanceRefresher := service.NewBalanceRefresher(pool, logger)
	balanceRefresher.Start(ctx)

	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(apphttp.RequestLogger(logger))
	r.Use(metrics.MetricsMiddleware(metrics.NewRegistry()))

	apphttp.RegisterRoutes(r, handler)

	server := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.AppPort),
		Handler:           r,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		logger.Info("server starting", "port", cfg.AppPort)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("server error", "error", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	sig := <-quit
	logger.Info("shutdown signal received", "signal", sig.String())

	ctxShutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(ctxShutdown); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
	} else {
		logger.Info("server exited gracefully")
	}
}

func newLogger(level string) *slog.Logger {
	var minLevel slog.Level

	switch level {
	case "DEBUG":
		minLevel = slog.LevelDebug
	case "INFO":
		minLevel = slog.LevelInfo
	case "WARN":
		minLevel = slog.LevelWarn
	case "ERROR":
		minLevel = slog.LevelError
	default:
		minLevel = slog.LevelInfo
	}

	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		AddSource: true,
		Level:     minLevel,
	})
	return slog.New(handler)
}
