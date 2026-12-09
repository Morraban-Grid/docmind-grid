// Command api starts the docmind-grid REST API.
package main

import (
	"log/slog"
	"os"

	"github.com/gin-gonic/gin"

	"github.com/Morraban-Grid/docmind-grid/services/api/internal/auth"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/config"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/handler"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/repository"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/service"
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

	gin.SetMode(gin.ReleaseMode)
	svc := service.NewAuthService(repository.NewUserRepository(db), tokens)
	r := handler.NewRouter(logger, svc, tokens)

	logger.Info("starting api", "port", cfg.Port)
	return r.Run(":" + cfg.Port)
}
