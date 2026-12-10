package handler

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"github.com/Morraban-Grid/docmind-grid/services/api/internal/auth"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/middleware"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/rag"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/ratelimit"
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

	// Optional limits; nil disables them.
	AuthLimiter  *ratelimit.Limiter
	QueryLimiter *ratelimit.Limiter
	QueryGate    *ratelimit.Gate
	// TrustedProxies are the only peers whose X-Forwarded-For is believed.
	TrustedProxies []string
}

// NewRouter wires all HTTP routes.
func NewRouter(d Deps) *gin.Engine {
	logger, svc, docSvc, maxUpload, tokens := d.Logger, d.Auth, d.Documents, d.MaxUpload, d.Tokens
	r := gin.New()
	// Gin trusts every proxy by default, which would let clients forge their IP address.
	if err := r.SetTrustedProxies(d.TrustedProxies); err != nil {
		panic("invalid trusted proxies: " + err.Error()) // configuration error at startup
	}
	r.Use(gin.Recovery(), middleware.Logging(logger))

	h := NewAuthHandler(svc)
	api := r.Group("/api")
	api.GET("/health", Health)
	authLimit := middleware.RateLimit(d.AuthLimiter, middleware.ByClientIP)
	api.POST("/auth/register", authLimit, h.Register)
	api.POST("/auth/login", authLimit, h.Login)
	protected := api.Group("", middleware.RequireAuth(tokens))
	protected.GET("/me", h.Me)

	dh := NewDocumentHandler(docSvc, maxUpload)
	protected.POST("/documents", dh.Upload)
	protected.GET("/documents", dh.List)
	protected.GET("/documents/:id", dh.Get)
	protected.DELETE("/documents/:id", dh.Delete)
	protected.POST("/documents/:id/reindex", dh.Reindex)

	protected.POST("/query",
		middleware.RateLimit(d.QueryLimiter, middleware.ByUser),
		middleware.ConcurrencyLimit(d.QueryGate, middleware.ByUser),
		NewQueryHandler(d.Querier, docSvc).Query)
	return r
}
