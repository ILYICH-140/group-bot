package turso

import (
	"context"
	"database/sql"
	"errors"

	"group-bot/internal/domain"
)

type StudentRepo struct{ db *sql.DB }

func NewStudentRepo(db *sql.DB) *StudentRepo { return &StudentRepo{db: db} }

const studentCols = `id, group_id, telegram_id, username, full_name, role, is_trusted, is_ill, remind_enabled, last_morning_msg`

func scanStudent(row interface{ Scan(dest ...any) error }) (domain.Student, error) {
	var s domain.Student
	var role string
	err := row.Scan(&s.ID, &s.GroupID, &s.TelegramID, &s.Username, &s.FullName, &role, &s.IsTrusted, &s.IsIll, &s.RemindEnabled, &s.LastMorningMsg)
	if err != nil {
		return domain.Student{}, err
	}
	s.Role = domain.Role(role)
	return s, nil
}

func (r *StudentRepo) Create(ctx context.Context, s domain.Student) (domain.Student, error) {
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO students (group_id, telegram_id, username, full_name, role, is_trusted, is_ill, remind_enabled, last_morning_msg)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		s.GroupID, s.TelegramID, s.Username, s.FullName, string(s.Role), s.IsTrusted, s.IsIll, s.RemindEnabled, s.LastMorningMsg)
	if err != nil {
		return domain.Student{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return domain.Student{}, err
	}
	s.ID = id
	return s, nil
}

func (r *StudentRepo) GetByID(ctx context.Context, id int64) (domain.Student, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+studentCols+` FROM students WHERE id = ?`, id)
	s, err := scanStudent(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Student{}, domain.ErrStudentNotFound
		}
		return domain.Student{}, err
	}
	return s, nil
}

func (r *StudentRepo) GetByTelegram(ctx context.Context, groupID, tgID int64) (domain.Student, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT `+studentCols+` FROM students WHERE group_id = ? AND telegram_id = ?`,
		groupID, tgID)
	s, err := scanStudent(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Student{}, domain.ErrStudentNotFound
		}
		return domain.Student{}, err
	}
	return s, nil
}

func (r *StudentRepo) FindByTelegram(ctx context.Context, tgID int64) ([]domain.Student, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+studentCols+` FROM students WHERE telegram_id = ? ORDER BY id`, tgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Student
	for rows.Next() {
		s, err := scanStudent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *StudentRepo) ListByGroup(ctx context.Context, groupID int64) ([]domain.Student, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+studentCols+` FROM students WHERE group_id = ? ORDER BY full_name COLLATE NOCASE, id`,
		groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Student
	for rows.Next() {
		s, err := scanStudent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *StudentRepo) Update(ctx context.Context, s domain.Student) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE students SET full_name = ?, username = ?, role = ?, is_trusted = ?, is_ill = ?, remind_enabled = ?, last_morning_msg = ?
		WHERE id = ?`,
		s.FullName, s.Username, string(s.Role), s.IsTrusted, s.IsIll, s.RemindEnabled, s.LastMorningMsg, s.ID)
	return err
}

func (r *StudentRepo) Delete(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM students WHERE id = ?`, id)
	return err
}
