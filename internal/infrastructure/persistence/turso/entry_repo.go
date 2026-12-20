package turso

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"group-bot/internal/domain"
)

type EntryRepo struct{ db *sql.DB }

func NewEntryRepo(db *sql.DB) *EntryRepo { return &EntryRepo{db: db} }

func (r *EntryRepo) Add(ctx context.Context, queueID, studentID int64) (int64, error) {
	var sortKey int64
	// Один запрос: sort_key = MAX+1, при конфликте (уже в очереди) не вставляем.
	err := r.db.QueryRowContext(ctx,
		`INSERT INTO queue_entries (queue_id, student_id, sort_key)
		 SELECT ?, ?, COALESCE(MAX(sort_key), 0) + 1 FROM queue_entries WHERE queue_id = ?
		 ON CONFLICT (queue_id, student_id) DO NOTHING
		 RETURNING sort_key`,
		queueID, studentID, queueID).Scan(&sortKey)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, domain.ErrAlreadyInQueue
		}
		return 0, fmt.Errorf("add entry: %w", err)
	}
	return sortKey, nil
}

func (r *EntryRepo) Remove(ctx context.Context, queueID, studentID int64) (bool, error) {
	res, err := r.db.ExecContext(ctx,
		`DELETE FROM queue_entries WHERE queue_id = ? AND student_id = ?`,
		queueID, studentID)
	if err != nil {
		return false, err
	}
	aff, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return aff > 0, nil
}

func (r *EntryRepo) List(ctx context.Context, queueID int64) ([]domain.QueueEntry, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, queue_id, student_id, sort_key FROM queue_entries WHERE queue_id = ? ORDER BY sort_key, id`,
		queueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.QueueEntry
	for rows.Next() {
		var e domain.QueueEntry
		if err := rows.Scan(&e.ID, &e.QueueID, &e.StudentID, &e.SortKey); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r *EntryRepo) SkipWithNext(ctx context.Context, queueID, studentID int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var myKey int64
	err = tx.QueryRowContext(ctx,
		`SELECT sort_key FROM queue_entries WHERE queue_id = ? AND student_id = ?`,
		queueID, studentID).Scan(&myKey)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrNotInQueue
	}
	if err != nil {
		return err
	}

	var nextKey sql.NullInt64
	if err := tx.QueryRowContext(ctx,
		`SELECT MIN(sort_key) FROM queue_entries WHERE queue_id = ? AND sort_key > ?`,
		queueID, myKey).Scan(&nextKey); err != nil {
		return err
	}
	if !nextKey.Valid {
		return domain.ErrLastInQueue
	}

	// Меняем ключи местами. Поскольку sort_key уникален в рамках очереди (мы его контролируем при Add),
	// делаем через временное значение -myKey-1.
	tmp := -myKey - 1
	if _, err := tx.ExecContext(ctx,
		`UPDATE queue_entries SET sort_key = ? WHERE queue_id = ? AND student_id = ?`,
		tmp, queueID, studentID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE queue_entries SET sort_key = ? WHERE queue_id = ? AND sort_key = ?`,
		myKey, queueID, nextKey.Int64); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE queue_entries SET sort_key = ? WHERE queue_id = ? AND sort_key = ?`,
		nextKey.Int64, queueID, tmp); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *EntryRepo) RemoveByID(ctx context.Context, entryID int64) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM queue_entries WHERE id = ?`, entryID)
	if err != nil {
		return err
	}
	aff, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if aff == 0 {
		return domain.ErrNotInQueue
	}
	return nil
}

func (r *EntryRepo) Position(ctx context.Context, queueID, studentID int64) (int, error) {
	var pos int
	err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(DISTINCT sort_key) FROM queue_entries
		 WHERE queue_id = ?
		   AND sort_key <= (SELECT sort_key FROM queue_entries WHERE queue_id = ? AND student_id = ?)`,
		queueID, queueID, studentID).Scan(&pos)
	if err != nil {
		return 0, err
	}
	if pos == 0 {
		return 0, domain.ErrNotInQueue
	}
	return pos, nil
}

func (r *EntryRepo) RemoveByQueue(ctx context.Context, queueID int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM queue_entries WHERE queue_id = ?`, queueID)
	return err
}
