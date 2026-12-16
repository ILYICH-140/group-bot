package database

import (
	"database/sql"
	"testing"

	"group-bot/internal/config"
)

func setupTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := InitDB(config.DBConfig{LocalPath: ":memory:"})
	if err != nil {
		t.Fatalf("InitDB: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func insertTestStudent(t *testing.T, db *sql.DB, tgID int64, name string) int64 {
	t.Helper()
	res, err := db.Exec(`INSERT INTO students (telegram_id, full_name, role) VALUES (?, ?, 'student')`, tgID, name)
	if err != nil {
		t.Fatalf("insert student: %v", err)
	}
	id, _ := res.LastInsertId()
	return id
}
