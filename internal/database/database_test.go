package database

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func TestOpenAppliesMigrationsAndPersistsData(t *testing.T) {
	dsn := "file:" + filepath.Join(t.TempDir(), "test.db")
	ctx := context.Background()

	db, err := Open(ctx, dsn)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}

	if _, err := db.ExecContext(ctx, "INSERT INTO books (title, author) VALUES (?, ?)", "Go", "Gopher"); err != nil {
		t.Fatalf("insert book: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close db: %v", err)
	}

	db, err = Open(ctx, dsn)
	if err != nil {
		t.Fatalf("reopen Open() error = %v", err)
	}
	defer func() { _ = db.Close() }()

	var count int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM books").Scan(&count); err != nil {
		t.Fatalf("count books: %v", err)
	}
	if count != 1 {
		t.Fatalf("books count = %d, want 1", count)
	}

	var migrations int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations").Scan(&migrations); err != nil {
		t.Fatalf("count migrations: %v", err)
	}
	if migrations != 1 {
		t.Fatalf("schema_migrations count = %d, want 1", migrations)
	}
}

func TestOpenInvalidPath(t *testing.T) {
	dsn := "file:" + filepath.Join(t.TempDir(), "missing-dir", "test.db")
	db, err := Open(context.Background(), dsn)
	if err == nil {
		_ = db.Close()
		t.Fatal("Open() error = nil, want error")
	}
}

func TestBackupTo(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, "file:"+filepath.Join(t.TempDir(), "source.db"))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer func() { _ = db.Close() }()

	if _, err := db.ExecContext(ctx, "INSERT INTO books (title, author) VALUES (?, ?)", "Go", "Gopher"); err != nil {
		t.Fatalf("insert book: %v", err)
	}

	destination := filepath.Join(t.TempDir(), "backup.db")
	if err := BackupTo(ctx, db, destination); err != nil {
		t.Fatalf("BackupTo() error = %v", err)
	}

	backupDB, err := sql.Open("sqlite", "file:"+destination)
	if err != nil {
		t.Fatalf("open backup: %v", err)
	}
	defer func() { _ = backupDB.Close() }()

	var count int
	if err := backupDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM books").Scan(&count); err != nil {
		t.Fatalf("count backup books: %v", err)
	}
	if count != 1 {
		t.Fatalf("backup books count = %d, want 1", count)
	}

	if err := BackupTo(ctx, db, ""); err == nil {
		t.Fatal("BackupTo() empty destination error = nil, want error")
	}
}
