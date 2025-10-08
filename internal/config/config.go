package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	AppEnv            string
	AppPort           int
	DatabaseURL       string
	LogLevel          string
	DBMaxOpenConns    int
	DBMaxIdleConns    int
	DBConnMaxLifetime time.Duration
	MigrationsDir     string
}

// Load initializes configuration from environment variables
func Load(pathToDotEnv string) (*Config, error) {
	if pathToDotEnv != "" {
		_ = godotenv.Load(pathToDotEnv)
	} else {
		_ = godotenv.Load()
	}

	get := func(key, fallback string) string {
		if v, ok := os.LookupEnv(key); ok {
			return v
		}
		return fallback
	}

	appPortStr := get("APP_PORT", "8080")
	appPort, err := strconv.Atoi(appPortStr)
	if err != nil {
		return nil, fmt.Errorf("invalid APP_PORT: %w", err)
	}

	dbMaxOpenConns, err := strconv.Atoi(get("DB_MAX_OPEN_CONNS", "20"))
	if err != nil {
		return nil, fmt.Errorf("invalid DB_MAX_OPEN_CONNS: %w", err)
	}

	dbMaxIdleConns, err := strconv.Atoi(get("DB_MAX_IDLE_CONNS", "5"))
	if err != nil {
		return nil, fmt.Errorf("invalid DB_MAX_IDLE_CONNS: %w", err)
	}

	dbConnMaxLifetimeMinutes, err := strconv.Atoi(get("DB_CONN_MAX_LIFETIME_MINUTES", "5"))
	if err != nil {
		return nil, fmt.Errorf("invalid DB_CONN_MAX_LIFETIME_MINUTES: %w", err)
	}
	dbConnMaxLifetime := time.Duration(dbConnMaxLifetimeMinutes) * time.Minute

	dbURL := get("DATABASE_URL", "")
	if dbURL == "" {
		return nil, errors.New("DATABASE_URL is required")
	}

	return &Config{
		AppEnv:            get("APP_ENV", "development"),
		AppPort:           appPort,
		DatabaseURL:       dbURL,
		LogLevel:          get("LOG_LEVEL", "INFO"),
		DBMaxOpenConns:    dbMaxOpenConns,
		DBMaxIdleConns:    dbMaxIdleConns,
		DBConnMaxLifetime: dbConnMaxLifetime,
		MigrationsDir:     get("MIGRATIONS_DIR", "migrations"),
	}, nil
}
