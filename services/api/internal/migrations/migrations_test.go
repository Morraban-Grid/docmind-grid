package migrations_test

import (
	"context"
	"os"
	"testing"

	"gorm.io/gorm"

	"github.com/Morraban-Grid/docmind-grid/services/api/internal/domain"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/migrations"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/repository"
)

// These tests need a disposable PostgreSQL database: they drop its tables.
// CI provides one; locally set TEST_POSTGRES_DSN.
func connect(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN not set")
	}
	db, err := repository.Connect(dsn)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

// assertModelsMatch fails if a GORM model has a field without a column.
func assertModelsMatch(t *testing.T, db *gorm.DB) {
	t.Helper()
	for _, model := range []any{&domain.User{}, &domain.Document{}} {
		stmt := &gorm.Statement{DB: db}
		if err := stmt.Parse(model); err != nil {
			t.Fatal(err)
		}
		for _, column := range stmt.Schema.DBNames {
			if !db.Migrator().HasColumn(model, column) {
				t.Errorf("%s.%s is missing: add a migration", stmt.Schema.Table, column)
			}
		}
	}
}

func TestMigrationsUpDownAndMatchModels(t *testing.T) {
	db := connect(t)
	ctx := context.Background()
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	provider, err := migrations.NewProvider(sqlDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 0); err != nil {
		t.Fatal(err)
	}

	if n, err := migrations.Up(ctx, sqlDB); err != nil || n == 0 {
		t.Fatalf("first run: applied %d, %v", n, err)
	}
	assertModelsMatch(t, db)
	if n, err := migrations.Up(ctx, sqlDB); err != nil || n != 0 {
		t.Fatalf("second run must do nothing: applied %d, %v", n, err)
	}
	if _, err := provider.DownTo(ctx, 0); err != nil {
		t.Fatalf("down: %v", err)
	}
	if db.Migrator().HasTable(&domain.User{}) {
		t.Fatal("users table survived the down migration")
	}
}

func TestAdoptsSchemaCreatedByAutoMigrate(t *testing.T) {
	db := connect(t)
	ctx := context.Background()
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{"DROP TABLE IF EXISTS documents, users, goose_db_version"} {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.AutoMigrate(&domain.User{}, &domain.Document{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO users (id, email, password_hash) VALUES (gen_random_uuid(), 'kept@example.com', 'x')").Error; err != nil {
		t.Fatal(err)
	}

	if n, err := migrations.Up(ctx, sqlDB); err != nil || n == 0 {
		t.Fatalf("baseline over existing schema: applied %d, %v", n, err)
	}
	var count int64
	if err := db.Model(&domain.User{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("existing data lost: count=%d err=%v", count, err)
	}
	assertModelsMatch(t, db)
}
