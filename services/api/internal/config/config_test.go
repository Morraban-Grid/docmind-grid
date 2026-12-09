package config_test

import (
	"strings"
	"testing"

	"github.com/Morraban-Grid/docmind-grid/services/api/internal/config"
)

func setValid(t *testing.T) {
	t.Helper()
	for k, v := range map[string]string{
		"JWT_SECRET": strings.Repeat("s", 32), "POSTGRES_USER": "u", "POSTGRES_PASSWORD": "p",
		"POSTGRES_DB": "d", "MINIO_ROOT_USER": "m", "MINIO_ROOT_PASSWORD": "mp",
		"INTERNAL_TOKEN": strings.Repeat("t", 16),
	} {
		t.Setenv(k, v)
	}
}

func TestLoadValid(t *testing.T) {
	setValid(t)
	cfg, err := config.Load()
	if err != nil || cfg.MaxUploadBytes != 10<<20 || cfg.RagGRPCAddr != "localhost:50051" {
		t.Fatalf("unexpected: %+v %v", cfg, err)
	}
}

func TestLoadRequiresSecrets(t *testing.T) {
	for _, key := range []string{"JWT_SECRET", "POSTGRES_PASSWORD", "MINIO_ROOT_PASSWORD", "INTERNAL_TOKEN"} {
		setValid(t)
		t.Setenv(key, "")
		if _, err := config.Load(); err == nil {
			t.Errorf("%s missing: expected error", key)
		}
	}
	setValid(t)
	t.Setenv("INTERNAL_TOKEN", "short")
	if _, err := config.Load(); err == nil {
		t.Error("short INTERNAL_TOKEN accepted")
	}
	setValid(t)
	t.Setenv("MAX_UPLOAD_MB", "-1")
	if _, err := config.Load(); err == nil {
		t.Error("negative MAX_UPLOAD_MB accepted")
	}
}
