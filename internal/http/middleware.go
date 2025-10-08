package http

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
)

// RequestLogger creates Gin middleware for structured HTTP request logging
// Captures method, path, status code, latency, client IP and user agent
// Logs at different levels based on HTTP status code (error/warn/info)
func RequestLogger(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		latency := time.Since(start)

		status := c.Writer.Status()
		clientIP := c.ClientIP()
		userAgent := c.Request.UserAgent()

		logFields := []any{
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", status,
			"latency_ms", latency.Milliseconds(),
			"client_ip", clientIP,
			"user_agent", userAgent,
		}

		switch {
		case status >= 500:
			logger.Error("request error", logFields...)
		case status >= 400:
			logger.Warn("client error", logFields...)
		default:
			logger.Info("request", logFields...)
		}
	}
}
