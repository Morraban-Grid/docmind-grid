package handler

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"github.com/Morraban-Grid/docmind-grid/services/api/internal/auth"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/middleware"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/service"
)

// NewRouter wires all HTTP routes.
func NewRouter(logger *slog.Logger, svc *service.AuthService, tokens *auth.TokenManager) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery(), middleware.Logging(logger))

	h := NewAuthHandler(svc)
	api := r.Group("/api")
	api.GET("/health", Health)
	api.POST("/auth/register", h.Register)
	api.POST("/auth/login", h.Login)
	api.GET("/me", middleware.RequireAuth(tokens), h.Me)
	return r
}
