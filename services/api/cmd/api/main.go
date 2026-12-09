// Command api starts the docmind-grid REST API.
package main

import (
	"log/slog"
	"os"

	"github.com/gin-gonic/gin"

	"github.com/Morraban-Grid/docmind-grid/services/api/internal/config"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/handler"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/middleware"
)

func main() {
	cfg := config.Load()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery(), middleware.Logging(logger))
	r.GET("/api/health", handler.Health)

	logger.Info("starting api", "port", cfg.Port)
	if err := r.Run(":" + cfg.Port); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
