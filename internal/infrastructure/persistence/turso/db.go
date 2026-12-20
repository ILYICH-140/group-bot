package turso

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/pressly/goose/v3"
	_ "github.com/tursodatabase/libsql-client-go/libsql"
	_ "modernc.org/sqlite"

	"group-bot/internal/migrations"
)

type Config struct {
	LocalPath  string
	TursoURL   string
	TursoToken string
}

func Open(ctx context.Context, cfg Config) (*sql.DB, error) {
	driver := "sqlite"
	dsn := cfg.LocalPath
	if cfg.TursoURL != "" && cfg.TursoToken != "" {
		driver = "libsql"
		dsn = fmt.Sprintf("%s?authToken=%s", cfg.TursoURL, cfg.TursoToken)
	}

	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}

	if driver == "sqlite" {
		db.SetMaxOpenConns(1)
	} else {
		db.SetMaxOpenConns(8)
		db.SetConnMaxLifetime(3 * time.Minute)
	}

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping db: %w", err)
	}

	if driver == "sqlite" {
		_, _ = db.ExecContext(ctx, `PRAGMA foreign_keys = ON`)
	}

	if err := Migrate(ctx, db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return db, nil
}

func Migrate(ctx context.Context, db *sql.DB) error {
	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("sqlite3"); err != nil {
		return err
	}
	return goose.UpContext(ctx, db, ".")
}
