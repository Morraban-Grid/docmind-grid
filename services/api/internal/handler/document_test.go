package handler_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/Morraban-Grid/docmind-grid/services/api/internal/domain"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/rag"
)

type fakeStore struct {
	mu   sync.Mutex
	objs map[string][]byte
}

func newFakeStore() *fakeStore { return &fakeStore{objs: map[string][]byte{}} }

func (f *fakeStore) Put(_ context.Context, key string, r io.Reader, _ int64, _ string) error {
	b, _ := io.ReadAll(r)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.objs[key] = b
	return nil
}

func (f *fakeStore) Delete(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.objs, key)
	return nil
}

type fakeIndexer struct {
	onQuery     func()
	queryChunks []rag.Chunk
	queryErr    error
	queryUser   string
	queryTopK   int32
	indexErr    error
	deleteErr   error
	onIndex     func()
	indexCalls  int
	deleteCalls int
}

func (f *fakeIndexer) IndexDocument(_ context.Context, _ *domain.Document) error {
	f.indexCalls++
	if f.onIndex != nil {
		f.onIndex()
	}
	return f.indexErr
}

func (f *fakeIndexer) Query(_ context.Context, userID, _ string, topK int32, emit func(rag.Chunk) error) error {
	f.queryUser, f.queryTopK = userID, topK
	if f.onQuery != nil {
		f.onQuery()
	}
	for _, c := range f.queryChunks {
		if err := emit(c); err != nil {
			return err
		}
	}
	return f.queryErr
}

func (f *fakeIndexer) DeleteDocument(_ context.Context, _, _ string) error {
	f.deleteCalls++
	return f.deleteErr
}

func docx(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("word/document.xml")
	_, _ = w.Write([]byte("<w:document/>"))
	_ = zw.Close()
	return buf.Bytes()
}

func upload(r *gin.Engine, token, filename string, content []byte) *httptest.ResponseRecorder {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, _ := mw.CreateFormFile("file", filename)
	_, _ = part.Write(content)
	_ = mw.Close()
	req := httptest.NewRequest("POST", "/api/documents", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func signup(t *testing.T, r *gin.Engine, email string) string {
	t.Helper()
	body := `{"email":"` + email + `","password":"correct-horse"}`
	do(r, "POST", "/api/auth/register", body, "")
	w := do(r, "POST", "/api/auth/login", body, "")
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &tok)
	return tok.AccessToken
}

func TestUploadAcceptsPDFAndDOCX(t *testing.T) {
	r := newTestRouter(t)
	tok := signup(t, r, "a@b.co")
	if w := upload(r, tok, "notes.pdf", []byte("%PDF-1.4 test")); w.Code != http.StatusCreated {
		t.Fatalf("pdf: got %d: %s", w.Code, w.Body)
	} else if strings.Contains(w.Body.String(), "object_key") || strings.Contains(w.Body.String(), "user_id") {
		t.Fatalf("response leaks internals: %s", w.Body)
	}
	if w := upload(r, tok, "report.docx", docx(t)); w.Code != http.StatusCreated {
		t.Fatalf("docx: got %d: %s", w.Code, w.Body)
	}
	w := do(r, "GET", "/api/documents", "", tok)
	if w.Code != http.StatusOK || strings.Count(w.Body.String(), `"filename"`) != 2 {
		t.Fatalf("list: %d %s", w.Code, w.Body)
	}
}

func TestUploadRejectsInvalidFiles(t *testing.T) {
	r := newTestRouter(t)
	tok := signup(t, r, "a@b.co")
	cases := []struct {
		name     string
		filename string
		content  []byte
		want     int
	}{
		{"exe renamed to pdf", "evil.pdf", []byte("MZ\x90\x00"), http.StatusUnsupportedMediaType},
		{"plain zip as docx", "fake.docx", []byte("PK\x05\x06" + strings.Repeat("\x00", 18)), http.StatusUnsupportedMediaType},
		{"wrong extension", "notes.txt", []byte("%PDF-1.4"), http.StatusUnsupportedMediaType},
		{"empty", "empty.pdf", []byte{}, http.StatusBadRequest},
		{"too large", "big.pdf", append([]byte("%PDF-"), make([]byte, testMaxUpload)...), http.StatusRequestEntityTooLarge},
	}
	for _, c := range cases {
		if w := upload(r, tok, c.filename, c.content); w.Code != c.want {
			t.Errorf("%s: got %d, want %d", c.name, w.Code, c.want)
		}
	}
}

func TestDocumentsRequireAuth(t *testing.T) {
	r := newTestRouter(t)
	if w := upload(r, "", "a.pdf", []byte("%PDF-1")); w.Code != http.StatusUnauthorized {
		t.Fatalf("got %d", w.Code)
	}
}

func TestUsersCannotAccessEachOthersDocuments(t *testing.T) {
	r := newTestRouter(t)
	alice, bob := signup(t, r, "alice@b.co"), signup(t, r, "bob@b.co")
	w := upload(r, alice, "secret.pdf", []byte("%PDF-1.4"))
	var doc struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &doc)

	if w := do(r, "GET", "/api/documents/"+doc.ID, "", bob); w.Code != http.StatusNotFound {
		t.Errorf("bob get: got %d, want 404", w.Code)
	}
	if w := do(r, "DELETE", "/api/documents/"+doc.ID, "", bob); w.Code != http.StatusNotFound {
		t.Errorf("bob delete: got %d, want 404", w.Code)
	}
	if w := do(r, "GET", "/api/documents", "", bob); strings.Contains(w.Body.String(), "secret.pdf") {
		t.Errorf("bob list leaks alice's document: %s", w.Body)
	}
	if w := do(r, "DELETE", "/api/documents/"+doc.ID, "", alice); w.Code != http.StatusNoContent {
		t.Errorf("alice delete: got %d, want 204", w.Code)
	}
	if w := do(r, "GET", "/api/documents/"+doc.ID, "", alice); w.Code != http.StatusNotFound {
		t.Errorf("after delete: got %d, want 404", w.Code)
	}
	if w := do(r, "GET", "/api/documents/not-a-uuid", "", alice); w.Code != http.StatusBadRequest {
		t.Errorf("bad id: got %d, want 400", w.Code)
	}
}

func uploadID(t *testing.T, r *gin.Engine, tok string) string {
	t.Helper()
	w := upload(r, tok, "a.pdf", []byte("%PDF-1.4"))
	var doc struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &doc)
	return doc.ID
}

func statusOf(t *testing.T, r *gin.Engine, tok, id string) string {
	t.Helper()
	w := do(r, "GET", "/api/documents/"+id, "", tok)
	var doc struct {
		Status string `json:"status"`
		Note   string `json:"status_note"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &doc)
	return doc.Status + "|" + doc.Note
}

func TestUploadTriggersIndexing(t *testing.T) {
	r, idx := newTestEnv(t)
	tok := signup(t, r, "a@b.co")
	id := uploadID(t, r, tok)
	if idx.indexCalls != 1 {
		t.Fatalf("index calls = %d", idx.indexCalls)
	}
	if got := statusOf(t, r, tok, id); got != "ready|" {
		t.Fatalf("status = %q", got)
	}
}

func TestIndexingFailureAndReindex(t *testing.T) {
	r, idx := newTestEnv(t)
	tok := signup(t, r, "a@b.co")

	idx.indexErr = errors.New("boom: internal detail")
	id := uploadID(t, r, tok)
	got := statusOf(t, r, tok, id)
	if !strings.HasPrefix(got, "failed|") || strings.Contains(got, "boom") {
		t.Fatalf("status = %q (must be failed and not leak internals)", got)
	}

	idx.indexErr = domain.ErrNoExtractableText
	do(r, "POST", "/api/documents/"+id+"/reindex", "", tok)
	if got := statusOf(t, r, tok, id); !strings.Contains(got, "scanned PDFs") {
		t.Fatalf("status = %q", got)
	}

	idx.indexErr = nil
	if w := do(r, "POST", "/api/documents/"+id+"/reindex", "", tok); w.Code != http.StatusAccepted {
		t.Fatalf("reindex: %d %s", w.Code, w.Body)
	}
	if got := statusOf(t, r, tok, id); got != "ready|" {
		t.Fatalf("status = %q", got)
	}
}

func TestReindexRejectedWhileProcessingAndForOtherUsers(t *testing.T) {
	r, idx := newTestEnv(t)
	alice, bob := signup(t, r, "alice@b.co"), signup(t, r, "bob@b.co")
	id := uploadID(t, r, alice)

	// While a (re)index job is running the document is "processing": a second reindex is refused.
	var during int
	idx.onIndex = func() { during = do(r, "POST", "/api/documents/"+id+"/reindex", "", alice).Code }
	if w := do(r, "POST", "/api/documents/"+id+"/reindex", "", alice); w.Code != http.StatusAccepted {
		t.Fatalf("reindex = %d", w.Code)
	}
	if during != http.StatusConflict {
		t.Fatalf("reindex while processing = %d, want 409", during)
	}

	idx.onIndex = nil
	if w := do(r, "POST", "/api/documents/"+id+"/reindex", "", bob); w.Code != http.StatusNotFound {
		t.Fatalf("bob reindex = %d, want 404", w.Code)
	}
}

func TestDeleteRemovesVectorsFirst(t *testing.T) {
	r, idx := newTestEnv(t)
	tok := signup(t, r, "a@b.co")
	id := uploadID(t, r, tok)

	idx.deleteErr = errors.Join(domain.ErrRagUnavailable, errors.New("down"))
	if w := do(r, "DELETE", "/api/documents/"+id, "", tok); w.Code != http.StatusBadGateway {
		t.Fatalf("delete with rag down = %d, want 502", w.Code)
	}
	if w := do(r, "GET", "/api/documents/"+id, "", tok); w.Code != http.StatusOK {
		t.Fatalf("document must remain after failed delete, got %d", w.Code)
	}

	idx.deleteErr = nil
	if w := do(r, "DELETE", "/api/documents/"+id, "", tok); w.Code != http.StatusNoContent {
		t.Fatalf("delete = %d", w.Code)
	}
}

func TestDeleteDuringIndexingCleansUpVectors(t *testing.T) {
	r, idx := newTestEnv(t)
	tok := signup(t, r, "a@b.co")
	var id string
	idx.onIndex = func() {
		// Simulate the user deleting the document while the background job is running.
		if id == "" {
			w := do(r, "GET", "/api/documents", "", tok)
			var docs []struct {
				ID string `json:"id"`
			}
			_ = json.Unmarshal(w.Body.Bytes(), &docs)
			id = docs[0].ID
			do(r, "DELETE", "/api/documents/"+id, "", tok)
		}
	}
	upload(r, tok, "a.pdf", []byte("%PDF-1.4"))
	// One call from the explicit delete, one from the post-index cleanup.
	if idx.deleteCalls != 2 {
		t.Fatalf("delete calls = %d, want 2", idx.deleteCalls)
	}
}
