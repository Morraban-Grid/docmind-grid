package service

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Morraban-Grid/docmind-grid/services/api/internal/domain"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/rag"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/repository"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/storage"
)

// DocumentService handles upload and management of user documents.
type DocumentService struct {
	docs    repository.DocumentRepository
	store   storage.ObjectStorage
	indexer rag.Indexer
	maxSize int64
	// runAsync executes background work; tests replace it to run synchronously.
	runAsync func(func())
}

const indexTimeout = 10 * time.Minute

// NewDocumentService builds a DocumentService. maxSize is in bytes.
func NewDocumentService(docs repository.DocumentRepository, store storage.ObjectStorage, indexer rag.Indexer, maxSize int64) *DocumentService {
	return &DocumentService{docs: docs, store: store, indexer: indexer, maxSize: maxSize, runAsync: func(f func()) { go f() }}
}

// SetAsyncRunner overrides how background indexing is executed (used in tests).
func (s *DocumentService) SetAsyncRunner(run func(func())) { s.runAsync = run }

// Upload validates the file, stores it and records its metadata.
func (s *DocumentService) Upload(ctx context.Context, userID uuid.UUID, filename string, r io.Reader) (*domain.Document, error) {
	data, err := io.ReadAll(io.LimitReader(r, s.maxSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, domain.ErrEmptyFile
	}
	if int64(len(data)) > s.maxSize {
		return nil, domain.ErrFileTooLarge
	}
	contentType, err := detectType(filename, data)
	if err != nil {
		return nil, err
	}

	id := uuid.New()
	doc := &domain.Document{
		ID:          id,
		UserID:      userID,
		Filename:    sanitizeFilename(filename),
		ContentType: contentType,
		SizeBytes:   int64(len(data)),
		ObjectKey:   fmt.Sprintf("%s/%s", userID, id), // never derived from user input
		Status:      domain.StatusProcessing,
		CreatedAt:   time.Now(),
	}
	if err := s.store.Put(ctx, doc.ObjectKey, bytes.NewReader(data), doc.SizeBytes, contentType); err != nil {
		return nil, fmt.Errorf("store object: %w", err)
	}
	if err := s.docs.Create(ctx, doc); err != nil {
		_ = s.store.Delete(ctx, doc.ObjectKey) // avoid orphaned objects
		return nil, err
	}
	s.runAsync(func() { s.index(doc) })
	return doc, nil
}

// Reindex retries indexing of a document that is not currently being processed.
func (s *DocumentService) Reindex(ctx context.Context, userID, id uuid.UUID) (*domain.Document, error) {
	doc, err := s.docs.FindByIDForUser(ctx, id, userID)
	if err != nil {
		return nil, err
	}
	started, err := s.docs.TryStartProcessing(ctx, id, userID)
	if err != nil {
		return nil, err
	}
	if !started {
		return nil, domain.ErrNotReindexable
	}
	doc.Status, doc.StatusNote = domain.StatusProcessing, ""
	s.runAsync(func() { s.index(doc) })
	return doc, nil
}

// InterruptedNote explains why a document failed after an API restart.
const InterruptedNote = "indexing was interrupted by a restart, press Reindex"

// RecoverInterrupted marks documents left in processing by a previous run as failed, so they
// can be reindexed. Call it once at startup; it assumes a single API instance.
func (s *DocumentService) RecoverInterrupted(ctx context.Context) (int64, error) {
	return s.docs.FailAllProcessing(ctx, InterruptedNote)
}

// index runs in the background and records the outcome on the document.
func (s *DocumentService) index(doc *domain.Document) {
	ctx, cancel := context.WithTimeout(context.Background(), indexTimeout)
	defer cancel()

	status, note := domain.StatusReady, ""
	if err := s.indexer.IndexDocument(ctx, doc); err != nil {
		status = domain.StatusFailed
		note = "indexing failed, try again later"
		if errors.Is(err, domain.ErrNoExtractableText) {
			note = domain.ErrNoExtractableText.Error()
		}
		slog.Error("indexing failed", "document_id", doc.ID, "error", err)
	}
	err := s.docs.UpdateStatus(ctx, doc.ID, status, note)
	if errors.Is(err, domain.ErrDocumentNotFound) {
		// The document was deleted while indexing: remove vectors that may have been written.
		if derr := s.indexer.DeleteDocument(ctx, doc.UserID.String(), doc.ID.String()); derr != nil {
			slog.Error("cleanup after concurrent delete failed", "document_id", doc.ID, "error", derr)
		}
		return
	}
	if err != nil {
		slog.Error("update status failed", "document_id", doc.ID, "error", err)
	}
}

// List returns the user's documents.
func (s *DocumentService) List(ctx context.Context, userID uuid.UUID) ([]domain.Document, error) {
	return s.docs.ListByUser(ctx, userID)
}

// Get returns one of the user's documents.
func (s *DocumentService) Get(ctx context.Context, userID, id uuid.UUID) (*domain.Document, error) {
	return s.docs.FindByIDForUser(ctx, id, userID)
}

// Delete removes a document and its stored object.
func (s *DocumentService) Delete(ctx context.Context, userID, id uuid.UUID) error {
	doc, err := s.docs.FindByIDForUser(ctx, id, userID)
	if err != nil {
		return err
	}
	// Remove vectors first: if this fails the document stays, so deleted content is never searchable.
	if err := s.indexer.DeleteDocument(ctx, userID.String(), id.String()); err != nil {
		return err
	}
	if err := s.store.Delete(ctx, doc.ObjectKey); err != nil {
		return fmt.Errorf("delete object: %w", err)
	}
	return s.docs.Delete(ctx, id, userID)
}

// detectType checks the real file signature, not just the client-provided name.
func detectType(filename string, data []byte) (string, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	switch {
	case ext == ".pdf" && bytes.HasPrefix(data, []byte("%PDF-")):
		return domain.ContentTypePDF, nil
	case ext == ".docx" && isDOCX(data):
		return domain.ContentTypeDOCX, nil
	}
	return "", domain.ErrUnsupportedFileType
}

func isDOCX(data []byte) bool {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return false
	}
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			return true
		}
	}
	return false
}

func sanitizeFilename(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, name)
	if name == "." || name == "/" || name == "" {
		return "document"
	}
	if len(name) > 200 {
		name = name[len(name)-200:]
	}
	return name
}
