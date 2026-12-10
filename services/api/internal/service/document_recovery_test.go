package service_test

import (
	"context"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/Morraban-Grid/docmind-grid/services/api/internal/domain"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/repository"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/service"
)

func TestRecoverInterruptedOnlyTouchesProcessingDocuments(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file::memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&domain.Document{}); err != nil {
		t.Fatal(err)
	}
	repo := repository.NewDocumentRepository(db)
	ctx, user := context.Background(), uuid.New()
	ids := map[string]uuid.UUID{}
	for _, status := range []string{domain.StatusProcessing, domain.StatusReady, domain.StatusFailed} {
		d := &domain.Document{ID: uuid.New(), UserID: user, Filename: status, ContentType: "x", ObjectKey: status, Status: status}
		if err := repo.Create(ctx, d); err != nil {
			t.Fatal(err)
		}
		ids[status] = d.ID
	}

	svc := service.NewDocumentService(repo, nil, nil, 1)
	n, err := svc.RecoverInterrupted(ctx)
	if err != nil || n != 1 {
		t.Fatalf("recovered %d, %v; want 1", n, err)
	}
	get := func(key string) *domain.Document {
		d, err := repo.FindByIDForUser(ctx, ids[key], user)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	if d := get(domain.StatusProcessing); d.Status != domain.StatusFailed || d.StatusNote != service.InterruptedNote {
		t.Errorf("stuck document = %q %q", d.Status, d.StatusNote)
	}
	if d := get(domain.StatusReady); d.Status != domain.StatusReady || d.StatusNote != "" {
		t.Errorf("ready document changed: %q %q", d.Status, d.StatusNote)
	}
	if d := get(domain.StatusFailed); d.StatusNote != "" {
		t.Errorf("failed document changed: %q", d.StatusNote)
	}
}
