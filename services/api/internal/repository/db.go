package repository

import (
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/Morraban-Grid/docmind-grid/services/api/internal/domain"
)

// Connect opens a PostgreSQL connection and migrates the schema.
func Connect(dsn string) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{TranslateError: true})
	if err != nil {
		return nil, err
	}
	if err := db.AutoMigrate(&domain.User{}, &domain.Document{}); err != nil {
		return nil, err
	}
	return db, nil
}
