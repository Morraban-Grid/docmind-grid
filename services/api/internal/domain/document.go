package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// Supported document content types.
const (
	ContentTypePDF  = "application/pdf"
	ContentTypeDOCX = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
)

// Indexing statuses of a document.
const (
	StatusProcessing = "processing"
	StatusReady      = "ready"
	StatusFailed     = "failed"
)

// Document is the metadata of an uploaded file. The file itself lives in object storage.
type Document struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	UserID      uuid.UUID `gorm:"type:uuid;not null;index" json:"-"`
	Filename    string    `gorm:"not null" json:"filename"`
	ContentType string    `gorm:"not null" json:"content_type"`
	SizeBytes   int64     `gorm:"not null" json:"size_bytes"`
	ObjectKey   string    `gorm:"not null" json:"-"`
	Status      string    `gorm:"not null;default:processing" json:"status"`
	StatusNote  string    `json:"status_note,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

// Document errors.
var (
	ErrDocumentNotFound    = errors.New("document not found")
	ErrFileTooLarge        = errors.New("file too large")
	ErrUnsupportedFileType = errors.New("unsupported file type: only PDF and DOCX are accepted")
	ErrEmptyFile           = errors.New("file is empty")
	ErrNoExtractableText   = errors.New("no extractable text in document (scanned PDFs are not supported)")
	ErrRagUnavailable      = errors.New("document index service unavailable")
	ErrInvalidQuestion     = errors.New("question must be 1-2000 characters")
	ErrNotReindexable      = errors.New("document is already being processed")
)
