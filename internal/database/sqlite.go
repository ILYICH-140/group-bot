package database

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"group-bot/internal/config"

	_ "github.com/tursodatabase/libsql-client-go/libsql"
	_ "modernc.org/sqlite"
)

// InitDB подключается к облачной БД Turso (если задан TURSO_URL) или к локальному файлу SQLite
func InitDB(cfg config.DBConfig) (*sql.DB, error) {
	driver := "sqlite"
	dsn := cfg.LocalPath

	if cfg.TursoURL != "" && cfg.TursoToken != "" {
		driver = "libsql"
		dsn = fmt.Sprintf("%s?authToken=%s", cfg.TursoURL, cfg.TursoToken)
	}

	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, err
	}

	if driver == "sqlite" {
		db.SetMaxOpenConns(1)
	} else {
		db.SetMaxOpenConns(8)
		db.SetConnMaxLifetime(3 * time.Minute)
		db.SetConnMaxIdleTime(1 * time.Minute)
	}

	if err := ensureSchema(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func ensureSchema(db *sql.DB) error {
	type tableDef struct {
		name   string
		create string
	}

	tables := []tableDef{
		{
			name: "students",
			create: `CREATE TABLE IF NOT EXISTS students (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				telegram_id INTEGER UNIQUE NOT NULL,
				full_name TEXT NOT NULL,
				role TEXT NOT NULL DEFAULT 'student',
				is_trusted BOOLEAN NOT NULL DEFAULT 0,
				is_ill BOOLEAN NOT NULL DEFAULT 0,
				remind_enabled BOOLEAN NOT NULL DEFAULT 1,
				physics_answers INTEGER NOT NULL DEFAULT 0,
				history_answers INTEGER NOT NULL DEFAULT 0,
				warned_once BOOLEAN NOT NULL DEFAULT 0,
				strikes INTEGER NOT NULL DEFAULT 0,
				last_violation_at TEXT NOT NULL DEFAULT '',
				last_morning_msg INTEGER NOT NULL DEFAULT 0
			)`,
		},
		{
			name: "queues",
			create: `CREATE TABLE IF NOT EXISTS queues (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				title TEXT NOT NULL,
				lesson_date TEXT NOT NULL,
				pair_number INTEGER NOT NULL DEFAULT 1,
				chat_id INTEGER NOT NULL,
				topic_id INTEGER NOT NULL DEFAULT 0,
				message_id INTEGER NOT NULL DEFAULT 0,
				is_open BOOLEAN NOT NULL DEFAULT 1,
				open_at TEXT NOT NULL DEFAULT ''
			)`,
		},
		{
			name: "queue_entries",
			create: `CREATE TABLE IF NOT EXISTS queue_entries (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				queue_id INTEGER NOT NULL,
				student_id INTEGER NOT NULL,
				position INTEGER NOT NULL,
				partner_id INTEGER,
				is_answered BOOLEAN NOT NULL DEFAULT 0,
				joined_at TEXT NOT NULL DEFAULT '',
				FOREIGN KEY (queue_id) REFERENCES queues(id) ON DELETE CASCADE,
				FOREIGN KEY (student_id) REFERENCES students(id) ON DELETE CASCADE,
				FOREIGN KEY (partner_id) REFERENCES students(id) ON DELETE SET NULL
			)`,
		},
		{
			name: "attendance",
			create: `CREATE TABLE IF NOT EXISTS attendance (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				student_id INTEGER NOT NULL,
				lesson_date TEXT NOT NULL,
				status TEXT NOT NULL,
				attended_pairs TEXT NOT NULL DEFAULT '',
				marked_by TEXT NOT NULL DEFAULT 'self',
				updated_at TEXT NOT NULL DEFAULT '',
				UNIQUE(student_id, lesson_date),
				FOREIGN KEY (student_id) REFERENCES students(id) ON DELETE CASCADE
			)`,
		},
		{
			name: "settings",
			create: `CREATE TABLE IF NOT EXISTS settings (
				key TEXT PRIMARY KEY,
				value TEXT NOT NULL
			)`,
		},
	}

	existing := make(map[string]string)
	rows, err := db.Query(`SELECT name, sql FROM sqlite_master WHERE type = 'table'`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var name string
		var ddl sql.NullString
		if err := rows.Scan(&name, &ddl); err != nil {
			_ = rows.Close()
			return err
		}
		if ddl.Valid {
			existing[strings.ToLower(name)] = strings.ToLower(ddl.String)
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()

	for _, t := range tables {
		if _, ok := existing[strings.ToLower(t.name)]; ok {
			continue
		}
		if _, err := db.Exec(t.create); err != nil {
			return fmt.Errorf("ошибка создания таблицы %s: %w", t.name, err)
		}
		existing[strings.ToLower(t.name)] = strings.ToLower(t.create)
	}

	type migration struct {
		table  string
		column string
		alter  string
	}
	migrations := []migration{
		{"students", "is_ill", `ALTER TABLE students ADD COLUMN is_ill BOOLEAN NOT NULL DEFAULT 0`},
		{"students", "remind_enabled", `ALTER TABLE students ADD COLUMN remind_enabled BOOLEAN NOT NULL DEFAULT 1`},
		{"attendance", "marked_by", `ALTER TABLE attendance ADD COLUMN marked_by TEXT NOT NULL DEFAULT 'self'`},
		{"attendance", "updated_at", `ALTER TABLE attendance ADD COLUMN updated_at TEXT NOT NULL DEFAULT ''`},
		{"queue_entries", "joined_at", `ALTER TABLE queue_entries ADD COLUMN joined_at TEXT NOT NULL DEFAULT ''`},
		{"students", "warned_once", `ALTER TABLE students ADD COLUMN warned_once BOOLEAN NOT NULL DEFAULT 0`},
		{"students", "strikes", `ALTER TABLE students ADD COLUMN strikes INTEGER NOT NULL DEFAULT 0`},
		{"students", "last_violation_at", `ALTER TABLE students ADD COLUMN last_violation_at TEXT NOT NULL DEFAULT ''`},
		{"students", "last_morning_msg", `ALTER TABLE students ADD COLUMN last_morning_msg INTEGER NOT NULL DEFAULT 0`},
	}

	for _, m := range migrations {
		ddl := existing[strings.ToLower(m.table)]
		if ddl != "" && strings.Contains(ddl, strings.ToLower(m.column)) {
			continue
		}
		if _, err := db.Exec(m.alter); err != nil {
			return fmt.Errorf("ошибка миграции %s.%s: %w", m.table, m.column, err)
		}
	}

	return nil
}
