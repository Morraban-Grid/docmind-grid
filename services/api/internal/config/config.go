// Package config loads service configuration from environment variables.
package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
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

	AuthRatePerMin  int
	QueryRatePerMin int
	MaxActiveQuery  int
	TrustedProxies  []string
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
	var proxies []string
	for _, p := range strings.Split(os.Getenv("TRUSTED_PROXIES"), ",") {
		if p = strings.TrimSpace(p); p == "" {
			continue
		}
		if _, _, err := net.ParseCIDR(p); err != nil && net.ParseIP(p) == nil {
			return Config{}, fmt.Errorf("TRUSTED_PROXIES: %q is not an IP or CIDR", p)
		}
		proxies = append(proxies, p)
	}
	authRate, err := positive("RATE_LIMIT_AUTH_PER_MIN", 10)
	if err != nil {
		return Config{}, err
	}
	queryRate, err := positive("RATE_LIMIT_QUERY_PER_MIN", 10)
	if err != nil {
		return Config{}, err
	}
	activeQueries, err := positive("MAX_CONCURRENT_QUERIES", 2)
	if err != nil {
		return Config{}, err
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

		AuthRatePerMin:  authRate,
		QueryRatePerMin: queryRate,
		MaxActiveQuery:  activeQueries,
		TrustedProxies:  proxies,
	}, nil
}

func positive(key string, fallback int) (int, error) {
	n, err := strconv.Atoi(getenv(key, strconv.Itoa(fallback)))
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer", key)
	}
	return n, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
