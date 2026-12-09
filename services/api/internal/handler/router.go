package handler

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"github.com/Morraban-Grid/docmind-grid/services/api/internal/auth"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/middleware"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/service"
)

// NewRouter wires all HTTP routes.
func NewRouter(logger *slog.Logger, svc *service.AuthService, docSvc *service.DocumentService, maxUpload int64, tokens *auth.TokenManager) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery(), middleware.Logging(logger))

	h := NewAuthHandler(svc)
	api := r.Group("/api")
	api.GET("/health", Health)
	api.POST("/auth/register", h.Register)
	api.POST("/auth/login", h.Login)
	protected := api.Group("", middleware.RequireAuth(tokens))
	protected.GET("/me", h.Me)

	d := NewDocumentHandler(docSvc, maxUpload)
	protected.POST("/documents", d.Upload)
	protected.GET("/documents", d.List)
	protected.GET("/documents/:id", d.Get)
	protected.DELETE("/documents/:id", d.Delete)
	protected.POST("/documents/:id/reindex", d.Reindex)
	return r
}
