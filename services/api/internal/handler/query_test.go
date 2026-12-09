package handler_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/Morraban-Grid/docmind-grid/services/api/internal/domain"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/rag"
)

func TestQueryStreamsSSEWithFilenames(t *testing.T) {
	r, idx := newTestEnv(t)
	tok := signup(t, r, "a@b.co")
	id := uploadID(t, r, tok)
	idx.queryChunks = []rag.Chunk{
		{Sources: []rag.Source{{DocumentID: id, Page: 2, Snippet: "vacation text"}}},
		{Text: "Twenty five "},
		{Text: "days [1]."},
	}

	w := do(r, "POST", "/api/query", `{"question":"How many days?","top_k":3}`, tok)
	if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/event-stream") {
		t.Fatalf("got %d %q", w.Code, w.Header().Get("Content-Type"))
	}
	body := w.Body.String()
	for _, want := range []string{
		"event: sources", `"filename":"a.pdf"`, `"page":2`,
		"event: token", `"text":"Twenty five "`, "event: done",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in:\n%s", want, body)
		}
	}
	if strings.Index(body, "event: sources") > strings.Index(body, "event: token") {
		t.Error("sources must be sent before tokens")
	}
	if idx.queryTopK != 3 || idx.queryUser == "" {
		t.Errorf("rpc args: user=%q topK=%d", idx.queryUser, idx.queryTopK)
	}
}

func TestQueryDoesNotLeakOtherUsersFilenames(t *testing.T) {
	r, idx := newTestEnv(t)
	alice, bob := signup(t, r, "alice@b.co"), signup(t, r, "bob@b.co")
	aliceDoc := uploadID(t, r, alice)
	// Even if the RAG layer returned a source id belonging to someone else, no filename is exposed.
	idx.queryChunks = []rag.Chunk{{Sources: []rag.Source{{DocumentID: aliceDoc, Page: 1}}}}
	w := do(r, "POST", "/api/query", `{"question":"q"}`, bob)
	if strings.Contains(w.Body.String(), "a.pdf") {
		t.Fatalf("leaked filename: %s", w.Body)
	}
}

func TestQueryValidationAndAuth(t *testing.T) {
	r, _ := newTestEnv(t)
	tok := signup(t, r, "a@b.co")
	if w := do(r, "POST", "/api/query", `{"question":"q"}`, ""); w.Code != http.StatusUnauthorized {
		t.Errorf("no auth: %d", w.Code)
	}
	for name, body := range map[string]string{
		"missing":    `{}`,
		"blank":      `{"question":"   "}`,
		"too long":   `{"question":"` + strings.Repeat("x", 2001) + `"}`,
		"neg top_k":  `{"question":"q","top_k":-1}`,
		"huge top_k": `{"question":"q","top_k":11}`,
	} {
		if w := do(r, "POST", "/api/query", body, tok); w.Code != http.StatusBadRequest {
			t.Errorf("%s: got %d, want 400", name, w.Code)
		}
	}
}

func TestQueryErrors(t *testing.T) {
	r, idx := newTestEnv(t)
	tok := signup(t, r, "a@b.co")

	idx.queryErr = errors.Join(domain.ErrRagUnavailable, errors.New("down"))
	w := do(r, "POST", "/api/query", `{"question":"q"}`, tok)
	if w.Code != http.StatusBadGateway || strings.Contains(w.Body.String(), "down") {
		t.Errorf("unavailable before stream: %d %s", w.Code, w.Body)
	}

	// Failure after the stream started is reported as an SSE error event without internals.
	idx.queryChunks = []rag.Chunk{{Text: "partial"}}
	idx.queryErr = errors.New("secret internal detail")
	w = do(r, "POST", "/api/query", `{"question":"q"}`, tok)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "event: error") || strings.Contains(w.Body.String(), "secret") {
		t.Errorf("mid-stream failure: %d %s", w.Code, w.Body)
	}
}
