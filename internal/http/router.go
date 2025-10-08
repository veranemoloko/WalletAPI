package http

import (
	"github.com/gin-gonic/gin"
)

// RegisterRoutes sets up all HTTP endpoints for wallet API and system endpoints
// Groups routes by version (v1) and system endpoints for better organization
func RegisterRoutes(r *gin.Engine, handler *Handler) {

	v1 := r.Group("/api/v1")
	{
		v1.POST("/create", handler.HandleCreateWallet)
		v1.POST("/wallet", handler.HandleChangeBalance)
		v1.GET("/wallets/:id", handler.HandleGetBalance)
	}

	system := r.Group("/system")
	{
		system.GET("/healthz", handler.HandleHealth)
		system.GET("/metrics", handler.HandleMetrics)
	}
}
