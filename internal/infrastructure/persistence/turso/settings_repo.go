package turso

import (
	"context"
	"database/sql"
	"errors"
)

type SettingsRepo struct{ db *sql.DB }

func NewSettingsRepo(db *sql.DB) *SettingsRepo { return &SettingsRepo{db: db} }

func (r *SettingsRepo) Get(ctx context.Context, groupID int64, key string) (string, error) {
	var val string
	err := r.db.QueryRowContext(ctx,
		`SELECT value FROM settings WHERE group_id = ? AND key = ?`, groupID, key).Scan(&val)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	return val, nil
}

func (r *SettingsRepo) Set(ctx context.Context, groupID int64, key, value string) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO settings (group_id, key, value) VALUES (?, ?, ?)
		 ON CONFLICT (group_id, key) DO UPDATE SET value = excluded.value`,
		groupID, key, value)
	return err
}
