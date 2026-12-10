package handler_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"github.com/Morraban-Grid/docmind-grid/services/api/internal/auth"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/domain"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/handler"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/repository"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/service"
)

const testMaxUpload = 1 << 20

const testSecret = "0123456789abcdef0123456789abcdef"

func newTestRouter(t *testing.T) *gin.Engine {
	t.Helper()
	r, _ := newTestEnv(t)
	return r
}

func newTestEnv(t *testing.T, options ...func(*handler.Deps)) (*gin.Engine, *fakeIndexer) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open("file::memory:"), &gorm.Config{TranslateError: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&domain.User{}, &domain.Document{}); err != nil {
		t.Fatal(err)
	}
	tokens, err := auth.NewTokenManager(testSecret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	svc := service.NewAuthService(repository.NewUserRepository(db), tokens)
	idx := &fakeIndexer{}
	docSvc := service.NewDocumentService(repository.NewDocumentRepository(db), newFakeStore(), idx, testMaxUpload)
	docSvc.SetAsyncRunner(func(f func()) { f() }) // run indexing synchronously in tests
	deps := handler.Deps{
		Logger: slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), Auth: svc, Documents: docSvc,
		Querier: idx, Tokens: tokens, MaxUpload: testMaxUpload,
	}
	for _, option := range options {
		option(&deps)
	}
	return handler.NewRouter(deps), idx
}

func do(r http.Handler, method, path, body, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestRegisterLoginMe(t *testing.T) {
	r := newTestRouter(t)
	body := `{"email":"Alice@Example.com","password":"correct-horse"}`

	if w := do(r, "POST", "/api/auth/register", body, ""); w.Code != http.StatusCreated {
		t.Fatalf("register: got %d: %s", w.Code, w.Body)
	} else if strings.Contains(w.Body.String(), "password") {
		t.Fatalf("response leaks password data: %s", w.Body)
	}
	if w := do(r, "POST", "/api/auth/register", body, ""); w.Code != http.StatusConflict {
		t.Fatalf("duplicate register: got %d", w.Code)
	}

	w := do(r, "POST", "/api/auth/login", body, "")
	if w.Code != http.StatusOK {
		t.Fatalf("login: got %d: %s", w.Code, w.Body)
	}
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &tok)

	w = do(r, "GET", "/api/me", "", tok.AccessToken)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "alice@example.com") {
		t.Fatalf("me: got %d: %s", w.Code, w.Body)
	}
}

func TestRegisterValidation(t *testing.T) {
	r := newTestRouter(t)
	for name, body := range map[string]string{
		"bad email":      `{"email":"nope","password":"correct-horse"}`,
		"short password": `{"email":"a@b.co","password":"short"}`,
		"long password":  `{"email":"a@b.co","password":"` + strings.Repeat("x", 73) + `"}`,
		"missing fields": `{}`,
	} {
		if w := do(r, "POST", "/api/auth/register", body, ""); w.Code != http.StatusBadRequest {
			t.Errorf("%s: got %d, want 400", name, w.Code)
		}
	}
}

func TestLoginRejectsBadCredentials(t *testing.T) {
	r := newTestRouter(t)
	do(r, "POST", "/api/auth/register", `{"email":"a@b.co","password":"correct-horse"}`, "")
	for name, body := range map[string]string{
		"wrong password": `{"email":"a@b.co","password":"wrong-password"}`,
		"unknown user":   `{"email":"z@b.co","password":"correct-horse"}`,
	} {
		if w := do(r, "POST", "/api/auth/login", body, ""); w.Code != http.StatusUnauthorized {
			t.Errorf("%s: got %d, want 401", name, w.Code)
		}
	}
}

func TestMeRequiresValidToken(t *testing.T) {
	r := newTestRouter(t)
	for name, token := range map[string]string{"none": "", "garbage": "abc.def.ghi"} {
		if w := do(r, "GET", "/api/me", "", token); w.Code != http.StatusUnauthorized {
			t.Errorf("%s: got %d, want 401", name, w.Code)
		}
	}
}
