package service

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Morraban-Grid/docmind-grid/services/api/internal/domain"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/repository"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/storage"
)

// DocumentService handles upload and management of user documents.
type DocumentService struct {
	docs    repository.DocumentRepository
	store   storage.ObjectStorage
	maxSize int64
}

// NewDocumentService builds a DocumentService. maxSize is in bytes.
func NewDocumentService(docs repository.DocumentRepository, store storage.ObjectStorage, maxSize int64) *DocumentService {
	return &DocumentService{docs: docs, store: store, maxSize: maxSize}
}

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
		CreatedAt:   time.Now(),
	}
	if err := s.store.Put(ctx, doc.ObjectKey, bytes.NewReader(data), doc.SizeBytes, contentType); err != nil {
		return nil, fmt.Errorf("store object: %w", err)
	}
	if err := s.docs.Create(ctx, doc); err != nil {
		_ = s.store.Delete(ctx, doc.ObjectKey) // avoid orphaned objects
		return nil, err
	}
	return doc, nil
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
