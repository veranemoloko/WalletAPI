package metrics

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	RequestCounter = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "wallet_api_requests_total",
			Help: "Total number of HTTP requests",
		},
		[]string{"method", "path"},
	)
	RequestDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "wallet_api_request_duration_seconds",
			Help:    "HTTP request duration in seconds",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "path"},
	)
	registry *prometheus.Registry
)

// NewRegistry creates and configures Prometheus metrics registry
// Registers custom metrics for API monitoring and performance tracking
func NewRegistry() *prometheus.Registry {
	registry = prometheus.NewRegistry()
	registry.MustRegister(RequestCounter)
	registry.MustRegister(RequestDuration)
	return registry
}

// PromRegistry returns the global Prometheus registry instance
// Provides access to registered metrics from other packages
func PromRegistry() *prometheus.Registry {
	return registry
}

// MetricsMiddleware creates Gin middleware for collecting API metrics
// Tracks request count and duration for performance monitoring
func MetricsMiddleware(r *prometheus.Registry) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		duration := time.Since(start).Seconds()

		path := c.FullPath()
		if path == "" {
			path = c.Request.URL.Path
		}

		RequestCounter.WithLabelValues(c.Request.Method, path).Inc()
		RequestDuration.WithLabelValues(c.Request.Method, path).Observe(duration)
	}
}

// Handler returns HTTP handler for Prometheus metrics endpoint
// Serves collected metrics in format compatible with Prometheus
func Handler() http.Handler {
	return promhttp.HandlerFor(registry, promhttp.HandlerOpts{})
}
