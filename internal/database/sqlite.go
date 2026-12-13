package database

import (
	"database/sql"
	"fmt"
	"os"

	_ "github.com/tursodatabase/libsql-client-go/libsql"
	_ "modernc.org/sqlite"
)

// InitDB подключается к облачной БД Turso (если задан TURSO_URL) или к локальному файлу SQLite
func InitDB(dbPath string) (*sql.DB, error) {
	tursoURL := os.Getenv("TURSO_URL")
	tursoToken := os.Getenv("TURSO_TOKEN")

	var db *sql.DB
	var err error

	if tursoURL != "" {
		connStr := fmt.Sprintf("%s?authToken=%s", tursoURL, tursoToken)
		db, err = sql.Open("libsql", connStr)
	} else {
		db, err = sql.Open("sqlite", dbPath)
	}

	if err != nil {
		return nil, fmt.Errorf("не удалось открыть БД: %w", err)
	}

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("ошибка соединения с БД: %w", err)
	}

	if tursoURL == "" {
		if _, err := db.Exec("PRAGMA foreign_keys = ON;"); err != nil {
			return nil, fmt.Errorf("не удалось включить foreign_keys: %w", err)
		}
	}

	if err := createTables(db); err != nil {
		return nil, err
	}

	return db, nil
}

func createTables(db *sql.DB) error {
	query := `
	CREATE TABLE IF NOT EXISTS students (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		telegram_id INTEGER UNIQUE NOT NULL,
		full_name TEXT NOT NULL,
		role TEXT NOT NULL DEFAULT 'student',
		is_trusted BOOLEAN NOT NULL DEFAULT 0,
		physics_answers INTEGER NOT NULL DEFAULT 0,
		history_answers INTEGER NOT NULL DEFAULT 0
	);


	CREATE TABLE IF NOT EXISTS queues (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		title TEXT NOT NULL,
		lesson_date TEXT NOT NULL,
		pair_number INTEGER NOT NULL DEFAULT 1,
		chat_id INTEGER NOT NULL,
		topic_id INTEGER NOT NULL DEFAULT 0,
		message_id INTEGER NOT NULL DEFAULT 0,
		is_open BOOLEAN NOT NULL DEFAULT 1,
		open_at TEXT NOT NULL DEFAULT ''
	);

	CREATE TABLE IF NOT EXISTS queue_entries (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		queue_id INTEGER NOT NULL,
		student_id INTEGER NOT NULL,
		position INTEGER NOT NULL,
		partner_id INTEGER,
		is_answered BOOLEAN NOT NULL DEFAULT 0,
		FOREIGN KEY (queue_id) REFERENCES queues(id) ON DELETE CASCADE,
		FOREIGN KEY (student_id) REFERENCES students(id) ON DELETE CASCADE,
		FOREIGN KEY (partner_id) REFERENCES students(id) ON DELETE SET NULL
	);

	CREATE TABLE IF NOT EXISTS attendance (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		student_id INTEGER NOT NULL,
		lesson_date TEXT NOT NULL,
		status TEXT NOT NULL,
		attended_pairs TEXT NOT NULL DEFAULT '',
		UNIQUE(student_id, lesson_date),
		FOREIGN KEY (student_id) REFERENCES students(id) ON DELETE CASCADE
	);

	CREATE TABLE IF NOT EXISTS settings (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	);
	`

	if _, err := db.Exec(query); err != nil {
		return fmt.Errorf("ошибка создания таблиц: %w", err)
	}

	return nil
}
