package turso

import (
	"context"
	"database/sql"
	"errors"

	"group-bot/internal/domain"
)

type GroupRepo struct{ db *sql.DB }

func NewGroupRepo(db *sql.DB) *GroupRepo { return &GroupRepo{db: db} }

func (r *GroupRepo) Create(ctx context.Context, g domain.Group) (domain.Group, error) {
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO groups (title, chat_id, topic_id) VALUES (?, ?, ?)`,
		g.Title, g.ChatID, g.TopicID)
	if err != nil {
		return domain.Group{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return domain.Group{}, err
	}
	g.ID = id
	return g, nil
}

func (r *GroupRepo) Get(ctx context.Context, id int64) (domain.Group, error) {
	var g domain.Group
	err := r.db.QueryRowContext(ctx,
		`SELECT id, title, chat_id, topic_id FROM groups WHERE id = ?`, id).
		Scan(&g.ID, &g.Title, &g.ChatID, &g.TopicID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Group{}, domain.ErrGroupNotFound
		}
		return domain.Group{}, err
	}
	return g, nil
}

func (r *GroupRepo) List(ctx context.Context) ([]domain.Group, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, title, chat_id, topic_id FROM groups ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Group
	for rows.Next() {
		var g domain.Group
		if err := rows.Scan(&g.ID, &g.Title, &g.ChatID, &g.TopicID); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (r *GroupRepo) SetTopic(ctx context.Context, groupID, chatID int64, topicID int) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE groups SET chat_id = ?, topic_id = ? WHERE id = ?`,
		chatID, topicID, groupID)
	return err
}

func (r *GroupRepo) Delete(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM groups WHERE id = ?`, id)
	return err
}
