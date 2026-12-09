package auth_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Morraban-Grid/docmind-grid/services/api/internal/auth"
)

const secret = "0123456789abcdef0123456789abcdef"

func TestRoundTrip(t *testing.T) {
	m, _ := auth.NewTokenManager(secret, time.Hour)
	id := uuid.New()
	tok, _ := m.Issue(id)
	got, err := m.Verify(tok)
	if err != nil || got != id {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestExpiredAndWrongSecretRejected(t *testing.T) {
	m, _ := auth.NewTokenManager(secret, -time.Minute)
	tok, _ := m.Issue(uuid.New())
	if _, err := m.Verify(tok); err == nil {
		t.Fatal("expired token accepted")
	}
	other, _ := auth.NewTokenManager("fedcba9876543210fedcba9876543210", time.Hour)
	tok2, _ := other.Issue(uuid.New())
	good, _ := auth.NewTokenManager(secret, time.Hour)
	if _, err := good.Verify(tok2); err == nil {
		t.Fatal("token signed with another secret accepted")
	}
}

func TestShortSecretRejected(t *testing.T) {
	if _, err := auth.NewTokenManager("short", time.Hour); err == nil {
		t.Fatal("short secret accepted")
	}
}
