package handler_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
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
