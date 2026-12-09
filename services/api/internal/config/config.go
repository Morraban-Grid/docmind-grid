// Package config loads service configuration from environment variables.
package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"time"
)

// Config holds runtime settings for the API service.
type Config struct {
	Port        string
	LogLevel    string
	DatabaseURL string
	JWTSecret   string
	TokenTTL    time.Duration

	MinIOEndpoint  string
	MinIOAccessKey string
	MinIOSecretKey string
	MinIOBucket    string
	MinIOUseSSL    bool
	MaxUploadBytes int64
	RagGRPCAddr    string
	InternalToken  string
}

// Load reads configuration from the environment and fails if required values are missing.
func Load() (Config, error) {
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		return Config{}, fmt.Errorf("JWT_SECRET is required")
	}
	user, pass, name := os.Getenv("POSTGRES_USER"), os.Getenv("POSTGRES_PASSWORD"), os.Getenv("POSTGRES_DB")
	if user == "" || pass == "" || name == "" {
		return Config{}, fmt.Errorf("POSTGRES_USER, POSTGRES_PASSWORD and POSTGRES_DB are required")
	}
	internalToken := os.Getenv("INTERNAL_TOKEN")
	if len(internalToken) < 16 {
		return Config{}, fmt.Errorf("INTERNAL_TOKEN is required and must be at least 16 characters")
	}
	minioUser, minioPass := os.Getenv("MINIO_ROOT_USER"), os.Getenv("MINIO_ROOT_PASSWORD")
	if minioUser == "" || minioPass == "" {
		return Config{}, fmt.Errorf("MINIO_ROOT_USER and MINIO_ROOT_PASSWORD are required")
	}
	maxMB, err := strconv.ParseInt(getenv("MAX_UPLOAD_MB", "10"), 10, 64)
	if err != nil || maxMB <= 0 {
		return Config{}, fmt.Errorf("MAX_UPLOAD_MB must be a positive integer")
	}
	dsn := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(user, pass),
		Host:     getenv("POSTGRES_HOST", "localhost") + ":" + getenv("POSTGRES_PORT", "5432"),
		Path:     name,
		RawQuery: "sslmode=" + getenv("POSTGRES_SSLMODE", "disable"),
	}
	return Config{
		Port:        getenv("API_PORT", "8080"),
		LogLevel:    getenv("LOG_LEVEL", "info"),
		DatabaseURL: dsn.String(),
		JWTSecret:   secret,
		TokenTTL:    time.Hour,

		MinIOEndpoint:  getenv("MINIO_ENDPOINT", "localhost:9000"),
		MinIOAccessKey: minioUser,
		MinIOSecretKey: minioPass,
		MinIOBucket:    getenv("MINIO_BUCKET", "documents"),
		MinIOUseSSL:    getenv("MINIO_USE_SSL", "false") == "true",
		MaxUploadBytes: maxMB << 20,
		RagGRPCAddr:    getenv("RAG_GRPC_ADDR", "localhost:50051"),
		InternalToken:  internalToken,
	}, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
