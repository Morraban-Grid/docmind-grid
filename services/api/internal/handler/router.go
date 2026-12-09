package handler

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"github.com/Morraban-Grid/docmind-grid/services/api/internal/auth"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/middleware"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/rag"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/service"
)

// Deps are the collaborators needed to build the router.
type Deps struct {
	Logger    *slog.Logger
	Auth      *service.AuthService
	Documents *service.DocumentService
	Querier   rag.Querier
	Tokens    *auth.TokenManager
	MaxUpload int64
}

// NewRouter wires all HTTP routes.
func NewRouter(d Deps) *gin.Engine {
	logger, svc, docSvc, maxUpload, tokens := d.Logger, d.Auth, d.Documents, d.MaxUpload, d.Tokens
	r := gin.New()
	r.Use(gin.Recovery(), middleware.Logging(logger))

	h := NewAuthHandler(svc)
	api := r.Group("/api")
	api.GET("/health", Health)
	api.POST("/auth/register", h.Register)
	api.POST("/auth/login", h.Login)
	protected := api.Group("", middleware.RequireAuth(tokens))
	protected.GET("/me", h.Me)

	dh := NewDocumentHandler(docSvc, maxUpload)
	protected.POST("/documents", dh.Upload)
	protected.GET("/documents", dh.List)
	protected.GET("/documents/:id", dh.Get)
	protected.DELETE("/documents/:id", dh.Delete)
	protected.POST("/documents/:id/reindex", dh.Reindex)

	protected.POST("/query", NewQueryHandler(d.Querier, docSvc).Query)
	return r
}
