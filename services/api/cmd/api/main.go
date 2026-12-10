// Command api starts the docmind-grid REST API.
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/gin-gonic/gin"

	"github.com/Morraban-Grid/docmind-grid/services/api/internal/auth"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/config"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/handler"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/migrations"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/rag"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/ratelimit"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/repository"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/service"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/storage"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	if err := run(logger); err != nil {
		logger.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	tokens, err := auth.NewTokenManager(cfg.JWTSecret, cfg.TokenTTL)
	if err != nil {
		return err
	}
	db, err := repository.Connect(cfg.DatabaseURL)
	if err != nil {
		return err
	}

	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	applied, err := migrations.Up(context.Background(), sqlDB)
	if err != nil {
		return err
	}
	logger.Info("database schema ready", "migrations_applied", applied)

	store, err := storage.NewMinIO(context.Background(), cfg.MinIOEndpoint, cfg.MinIOAccessKey,
		cfg.MinIOSecretKey, cfg.MinIOBucket, cfg.MinIOUseSSL)
	if err != nil {
		return err
	}

	ragClient, err := rag.NewClient(cfg.RagGRPCAddr, cfg.InternalToken)
	if err != nil {
		return err
	}
	defer ragClient.Close()

	gin.SetMode(gin.ReleaseMode)
	authSvc := service.NewAuthService(repository.NewUserRepository(db), tokens)
	docSvc := service.NewDocumentService(repository.NewDocumentRepository(db), store, ragClient, cfg.MaxUploadBytes)
	recovered, err := docSvc.RecoverInterrupted(context.Background())
	if err != nil {
		return err
	}
	if recovered > 0 {
		logger.Warn("marked interrupted documents as failed", "count", recovered)
	}

	r := handler.NewRouter(handler.Deps{
		Logger: logger, Auth: authSvc, Documents: docSvc, Querier: ragClient,
		Tokens: tokens, MaxUpload: cfg.MaxUploadBytes,
		AuthLimiter:    ratelimit.NewLimiter(cfg.AuthRatePerMin),
		QueryLimiter:   ratelimit.NewLimiter(cfg.QueryRatePerMin),
		QueryGate:      ratelimit.NewGate(cfg.MaxActiveQuery),
		TrustedProxies: cfg.TrustedProxies,
	})

	logger.Info("starting api", "port", cfg.Port)
	return r.Run(":" + cfg.Port)
}
