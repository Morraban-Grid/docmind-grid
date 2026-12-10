package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/Morraban-Grid/docmind-grid/services/api/internal/domain"
)

// DocumentRepository persists document metadata. All lookups are scoped to the owner.
type DocumentRepository interface {
	Create(ctx context.Context, d *domain.Document) error
	ListByUser(ctx context.Context, userID uuid.UUID) ([]domain.Document, error)
	FindByIDForUser(ctx context.Context, id, userID uuid.UUID) (*domain.Document, error)
	Delete(ctx context.Context, id, userID uuid.UUID) error
	// UpdateStatus changes indexing status; it returns ErrDocumentNotFound if the document is gone.
	UpdateStatus(ctx context.Context, id uuid.UUID, status, note string) error
	// TryStartProcessing atomically moves a non-processing document to processing.
	TryStartProcessing(ctx context.Context, id, userID uuid.UUID) (bool, error)
	// FailAllProcessing marks every document still in processing as failed and returns how many.
	FailAllProcessing(ctx context.Context, note string) (int64, error)
}

type gormDocumentRepository struct{ db *gorm.DB }

// NewDocumentRepository returns a GORM-backed DocumentRepository.
func NewDocumentRepository(db *gorm.DB) DocumentRepository { return &gormDocumentRepository{db: db} }

func (r *gormDocumentRepository) Create(ctx context.Context, d *domain.Document) error {
	return r.db.WithContext(ctx).Create(d).Error
}

func (r *gormDocumentRepository) ListByUser(ctx context.Context, userID uuid.UUID) ([]domain.Document, error) {
	docs := []domain.Document{}
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).Order("created_at DESC").Find(&docs).Error
	return docs, err
}

func (r *gormDocumentRepository) FindByIDForUser(ctx context.Context, id, userID uuid.UUID) (*domain.Document, error) {
	var d domain.Document
	err := r.db.WithContext(ctx).First(&d, "id = ? AND user_id = ?", id, userID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrDocumentNotFound
	}
	return &d, err
}

func (r *gormDocumentRepository) Delete(ctx context.Context, id, userID uuid.UUID) error {
	res := r.db.WithContext(ctx).Delete(&domain.Document{}, "id = ? AND user_id = ?", id, userID)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ErrDocumentNotFound
	}
	return nil
}

func (r *gormDocumentRepository) UpdateStatus(ctx context.Context, id uuid.UUID, status, note string) error {
	res := r.db.WithContext(ctx).Model(&domain.Document{}).Where("id = ?", id).
		Updates(map[string]any{"status": status, "status_note": note})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ErrDocumentNotFound
	}
	return nil
}

func (r *gormDocumentRepository) TryStartProcessing(ctx context.Context, id, userID uuid.UUID) (bool, error) {
	res := r.db.WithContext(ctx).Model(&domain.Document{}).
		Where("id = ? AND user_id = ? AND status <> ?", id, userID, domain.StatusProcessing).
		Updates(map[string]any{"status": domain.StatusProcessing, "status_note": ""})
	return res.RowsAffected == 1, res.Error
}

func (r *gormDocumentRepository) FailAllProcessing(ctx context.Context, note string) (int64, error) {
	res := r.db.WithContext(ctx).Model(&domain.Document{}).
		Where("status = ?", domain.StatusProcessing).
		Updates(map[string]any{"status": domain.StatusFailed, "status_note": note})
	return res.RowsAffected, res.Error
}
