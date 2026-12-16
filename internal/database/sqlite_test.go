package database

import (
	"database/sql"
	"path/filepath"
	"testing"

	"group-bot/internal/config"
)

func tableColumns(t *testing.T, db *sql.DB, table string) map[string]bool {
	t.Helper()
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		t.Fatalf("PRAGMA table_info(%s): %v", table, err)
	}
	defer rows.Close()

	cols := make(map[string]bool)
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			t.Fatalf("scan pragma: %v", err)
		}
		cols[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return cols
}

func TestEnsureSchemaIdempotent(t *testing.T) {
	db := setupTestDB(t)

	if err := ensureSchema(db); err != nil {
		t.Fatalf("ensureSchema second run: %v", err)
	}

	studentCols := tableColumns(t, db, "students")
	for _, col := range []string{
		"id", "telegram_id", "full_name", "role", "is_trusted", "is_ill",
		"remind_enabled", "physics_answers", "history_answers", "warned_once",
		"strikes", "last_violation_at", "last_morning_msg",
	} {
		if !studentCols[col] {
			t.Fatalf("students missing column %q", col)
		}
	}
	attCols := tableColumns(t, db, "attendance")
	for _, col := range []string{"marked_by", "updated_at"} {
		if !attCols[col] {
			t.Fatalf("attendance missing column %q", col)
		}
	}
	qeCols := tableColumns(t, db, "queue_entries")
	if !qeCols["joined_at"] {
		t.Fatal("queue_entries missing joined_at")
	}

	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name IN ('students','queues','queue_entries','attendance','settings')`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 5 {
		t.Fatalf("tables count=%d", count)
	}
}

func TestEnsureSchemaMigrations(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	// Старая схема без новых колонок
	if _, err := db.Exec(`CREATE TABLE students (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		telegram_id INTEGER UNIQUE NOT NULL,
		full_name TEXT NOT NULL,
		role TEXT NOT NULL DEFAULT 'student',
		is_trusted BOOLEAN NOT NULL DEFAULT 0,
		physics_answers INTEGER NOT NULL DEFAULT 0,
		history_answers INTEGER NOT NULL DEFAULT 0
	)`); err != nil {
		t.Fatal(err)
	}

	if err := ensureSchema(db); err != nil {
		t.Fatalf("ensureSchema migrations: %v", err)
	}

	cols := tableColumns(t, db, "students")
	for _, col := range []string{
		"is_ill", "remind_enabled", "warned_once", "strikes",
		"last_violation_at", "last_morning_msg",
	} {
		if !cols[col] {
			t.Fatalf("migration did not add students.%s", col)
		}
	}
}

func TestInitDBLocalFileAndFallback(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")

	db, err := InitDB(config.DBConfig{LocalPath: path})
	if err != nil {
		t.Fatalf("InitDB file: %v", err)
	}
	if err := db.Ping(); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	_ = db.Close()

	// Повторное открытие существующей базы не должно падать
	db2, err := InitDB(config.DBConfig{LocalPath: path})
	if err != nil {
		t.Fatalf("InitDB reopen: %v", err)
	}
	_ = db2.Close()

	// TURSO_URL без токена должен падать обратно на локальный sqlite, а не на libsql с локальным путём
	fallback := filepath.Join(dir, "fallback.db")
	db3, err := InitDB(config.DBConfig{
		LocalPath:  fallback,
		TursoURL:   "libsql://example.turso.io",
		TursoToken: "",
	})
	if err != nil {
		t.Fatalf("fallback to sqlite failed: %v", err)
	}
	_ = db3.Close()
}
