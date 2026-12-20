package turso

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"group-bot/internal/domain"
)

type QueueRepo struct{ db *sql.DB }

func NewQueueRepo(db *sql.DB) *QueueRepo { return &QueueRepo{db: db} }

const queueCols = `id, group_id, title, lesson_date, pair_number, chat_id, topic_id, message_id, is_open, open_at`

func scanQueue(row interface{ Scan(dest ...any) error }) (domain.Queue, error) {
	var q domain.Queue
	err := row.Scan(&q.ID, &q.GroupID, &q.Title, &q.LessonDate, &q.PairNumber, &q.ChatID, &q.TopicID, &q.MessageID, &q.IsOpen, &q.OpenAt)
	if err != nil {
		return domain.Queue{}, err
	}
	return q, nil
}

func (r *QueueRepo) Create(ctx context.Context, q domain.Queue) (domain.Queue, error) {
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO queues (group_id, title, lesson_date, pair_number, chat_id, topic_id, message_id, is_open, open_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		q.GroupID, q.Title, q.LessonDate, q.PairNumber, q.ChatID, q.TopicID, q.MessageID, q.IsOpen, q.OpenAt)
	if err != nil {
		return domain.Queue{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return domain.Queue{}, err
	}
	q.ID = id
	return q, nil
}

func (r *QueueRepo) Get(ctx context.Context, id int64) (domain.Queue, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+queueCols+` FROM queues WHERE id = ?`, id)
	q, err := scanQueue(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Queue{}, domain.ErrQueueNotFound
		}
		return domain.Queue{}, err
	}
	return q, nil
}

func (r *QueueRepo) ListByGroup(ctx context.Context, groupID int64, limit int) ([]domain.Queue, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+queueCols+` FROM queues WHERE group_id = ? ORDER BY id DESC LIMIT ?`,
		groupID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanQueues(rows)
}

func (r *QueueRepo) ListOpenByGroup(ctx context.Context, groupID int64) ([]domain.Queue, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+queueCols+` FROM queues WHERE group_id = ? AND is_open = 1 ORDER BY lesson_date, pair_number, id`,
		groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanQueues(rows)
}

func (r *QueueRepo) ListOpenByDate(ctx context.Context, groupID int64, date string) ([]domain.Queue, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+queueCols+` FROM queues WHERE group_id = ? AND lesson_date = ? AND is_open = 1 ORDER BY pair_number, id`,
		groupID, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanQueues(rows)
}

func (r *QueueRepo) ListReadyToOpen(ctx context.Context, nowMSK string) ([]domain.Queue, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+queueCols+` FROM queues WHERE is_open = 0 AND open_at != '' AND open_at <= ?`,
		nowMSK)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanQueues(rows)
}

func (r *QueueRepo) SetOpen(ctx context.Context, id int64, open bool) error {
	_, err := r.db.ExecContext(ctx, `UPDATE queues SET is_open = ?, open_at = '' WHERE id = ?`, open, id)
	return err
}

func (r *QueueRepo) MarkOpened(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `UPDATE queues SET is_open = 1, open_at = '' WHERE id = ?`, id)
	return err
}

func (r *QueueRepo) SetMessageID(ctx context.Context, id int64, messageID int) error {
	_, err := r.db.ExecContext(ctx, `UPDATE queues SET message_id = ? WHERE id = ?`, messageID, id)
	return err
}

func (r *QueueRepo) Delete(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM queues WHERE id = ?`, id)
	return err
}

func (r *QueueRepo) DeleteClosedBefore(ctx context.Context, before time.Time) (int64, error) {
	date := before.In(domain.MSK()).Format("2006-01-02")
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx,
		`DELETE FROM queue_entries WHERE queue_id IN (SELECT id FROM queues WHERE is_open = 0 AND lesson_date < ?)`,
		date); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx,
		`DELETE FROM queues WHERE is_open = 0 AND lesson_date < ?`, date)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return n, nil
}

func scanQueues(rows *sql.Rows) ([]domain.Queue, error) {
	var out []domain.Queue
	for rows.Next() {
		q, err := scanQueue(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}
