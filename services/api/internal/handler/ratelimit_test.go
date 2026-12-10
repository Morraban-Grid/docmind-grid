package handler_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Morraban-Grid/docmind-grid/services/api/internal/handler"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/rag"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/ratelimit"
)

func loginFrom(r http.Handler, remoteAddr, forwardedFor string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "/api/auth/login",
		strings.NewReader(`{"email":"a@b.co","password":"wrong-password"}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = remoteAddr
	if forwardedFor != "" {
		req.Header.Set("X-Forwarded-For", forwardedFor)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestLoginIsRateLimitedAndForgedHeadersAreIgnored(t *testing.T) {
	r, _ := newTestEnv(t, func(d *handler.Deps) { d.AuthLimiter = ratelimit.NewLimiter(3) })
	for i := range 3 {
		if w := loginFrom(r, "203.0.113.5:1000", ""); w.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d", i, w.Code)
		}
	}
	w := loginFrom(r, "203.0.113.5:1000", "198.51.100.1") // forged header from an untrusted peer
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Fatalf("got %d, Retry-After %q", w.Code, w.Header().Get("Retry-After"))
	}
	if w := loginFrom(r, "203.0.113.99:1000", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("other client was blocked: %d", w.Code)
	}
}

func TestTrustedProxyForwardsTheRealClient(t *testing.T) {
	r, _ := newTestEnv(t, func(d *handler.Deps) {
		d.AuthLimiter = ratelimit.NewLimiter(1)
		d.TrustedProxies = []string{"172.16.0.0/12"}
	})
	loginFrom(r, "172.18.0.2:1000", "198.51.100.1")
	if w := loginFrom(r, "172.18.0.2:1000", "198.51.100.1"); w.Code != http.StatusTooManyRequests {
		t.Fatalf("same client behind proxy: %d", w.Code)
	}
	if w := loginFrom(r, "172.18.0.2:1000", "198.51.100.2"); w.Code != http.StatusUnauthorized {
		t.Fatalf("different client behind proxy: %d", w.Code)
	}
}

func TestQueryLimitsArePerUser(t *testing.T) {
	r, idx := newTestEnv(t, func(d *handler.Deps) { d.QueryLimiter = ratelimit.NewLimiter(2) })
	alice, bob := signup(t, r, "alice@b.co"), signup(t, r, "bob@b.co")
	ask := func(tok string) int { return do(r, "POST", "/api/query", `{"question":"q"}`, tok).Code }
	idx.queryChunks = []rag.Chunk{{Text: "ok"}}
	if ask(alice) != 200 || ask(alice) != 200 || ask(alice) != 429 {
		t.Fatal("alice should be limited after 2 questions")
	}
	if code := ask(bob); code != 200 {
		t.Fatalf("bob = %d", code)
	}
}

func TestConcurrentQueriesAreCapped(t *testing.T) {
	gate := ratelimit.NewGate(1)
	r, idx := newTestEnv(t, func(d *handler.Deps) { d.QueryGate = gate })
	tok := signup(t, r, "a@b.co")

	var during int
	idx.queryChunks = []rag.Chunk{{Text: "ok"}}
	idx.onQuery = func() {
		idx.onQuery = nil
		during = do(r, "POST", "/api/query", `{"question":"second"}`, tok).Code
	}
	if w := do(r, "POST", "/api/query", `{"question":"first"}`, tok); w.Code != 200 {
		t.Fatalf("first = %d", w.Code)
	}
	if during != http.StatusTooManyRequests {
		t.Fatalf("concurrent question = %d, want 429", during)
	}
	if w := do(r, "POST", "/api/query", `{"question":"third"}`, tok); w.Code != 200 {
		t.Fatalf("after release = %d", w.Code)
	}
}
