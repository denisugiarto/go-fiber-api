package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/denzord/go-fiber-api/internal/config"
	"github.com/denzord/go-fiber-api/internal/database"
)

func main() {
	outputDir := flag.String("out", "./backups", "directory where the backup file is written")
	flag.Parse()

	if err := run(*outputDir); err != nil {
		slog.Error("backup failed", "error", err)
		os.Exit(1)
	}
}

func run(outputDir string) error {
	dsn := os.Getenv("DATABASE_DSN")
	if dsn == "" {
		dsn = config.DefaultDatabaseDSN
	}

	if err := os.MkdirAll(outputDir, 0o750); err != nil {
		return fmt.Errorf("create backup directory: %w", err)
	}

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() { _ = db.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}

	destination := filepath.Join(outputDir, "books-"+time.Now().UTC().Format("20060102T150405.000Z")+".db")
	if err := database.BackupTo(ctx, db, destination); err != nil {
		return err
	}

	slog.Info("backup created", "path", destination)
	return nil
}
