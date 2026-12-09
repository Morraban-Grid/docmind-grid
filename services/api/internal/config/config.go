// Package config loads service configuration from environment variables.
package config

import "os"

// Config holds runtime settings for the API service.
type Config struct {
	Port     string
	LogLevel string
}

// Load reads configuration from the environment, applying defaults.
func Load() Config {
	return Config{
		Port:     getenv("API_PORT", "8080"),
		LogLevel: getenv("LOG_LEVEL", "info"),
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
