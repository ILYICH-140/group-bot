package turso

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"group-bot/internal/domain"
)

type AttendanceRepo struct{ db *sql.DB }

func NewAttendanceRepo(db *sql.DB) *AttendanceRepo { return &AttendanceRepo{db: db} }

const attendanceCols = `id, student_id, lesson_date, status, attended_pairs, marked_by, updated_at`

func scanAttendance(row interface{ Scan(dest ...any) error }) (domain.Attendance, error) {
	var a domain.Attendance
	var status, markedBy string
	var updated int64
	if err := row.Scan(&a.ID, &a.StudentID, &a.LessonDate, &status, &a.AttendedPairs, &markedBy, &updated); err != nil {
		return domain.Attendance{}, err
	}
	a.Status = domain.AttendanceStatus(status)
	a.MarkedBy = domain.MarkedBy(markedBy)
	if updated != 0 {
		a.UpdatedAt = time.Unix(updated, 0).UTC()
	}
	return a, nil
}

func (r *AttendanceRepo) Set(ctx context.Context, a domain.Attendance) error {
	updated := a.UpdatedAt
	if updated.IsZero() {
		updated = time.Now().UTC()
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO attendance (student_id, lesson_date, status, attended_pairs, marked_by, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT (student_id, lesson_date) DO UPDATE SET
		   status = excluded.status,
		   attended_pairs = excluded.attended_pairs,
		   marked_by = excluded.marked_by,
		   updated_at = excluded.updated_at`,
		a.StudentID, a.LessonDate, string(a.Status), a.AttendedPairs, string(a.MarkedBy), updated.Unix())
	return err
}

func (r *AttendanceRepo) Get(ctx context.Context, studentID int64, date string) (domain.Attendance, bool, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT `+attendanceCols+` FROM attendance WHERE student_id = ? AND lesson_date = ?`,
		studentID, date)
	a, err := scanAttendance(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Attendance{}, false, nil
		}
		return domain.Attendance{}, false, err
	}
	return a, true, nil
}

func (r *AttendanceRepo) Delete(ctx context.Context, studentID int64, date string) error {
	_, err := r.db.ExecContext(ctx,
		`DELETE FROM attendance WHERE student_id = ? AND lesson_date = ?`, studentID, date)
	return err
}

func (r *AttendanceRepo) ClearIll(ctx context.Context, studentID int64, date string) error {
	_, err := r.db.ExecContext(ctx,
		`DELETE FROM attendance WHERE student_id = ? AND lesson_date = ? AND status = 'ill'`,
		studentID, date)
	return err
}

func (r *AttendanceRepo) ListByDate(ctx context.Context, groupID int64, date string) ([]domain.Attendance, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT a.id, a.student_id, a.lesson_date, a.status, a.attended_pairs, a.marked_by, a.updated_at
		 FROM attendance a
		 JOIN students s ON s.id = a.student_id
		 WHERE s.group_id = ? AND a.lesson_date = ?`,
		groupID, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanAttendances(rows)
}

func (r *AttendanceRepo) ListRangeByGroup(ctx context.Context, groupID int64, from, to string) ([]domain.Attendance, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT a.id, a.student_id, a.lesson_date, a.status, a.attended_pairs, a.marked_by, a.updated_at
		 FROM attendance a
		 JOIN students s ON s.id = a.student_id
		 WHERE s.group_id = ? AND a.lesson_date >= ? AND a.lesson_date <= ?`,
		groupID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanAttendances(rows)
}

func (r *AttendanceRepo) DeleteBefore(ctx context.Context, date string) (int64, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM attendance WHERE lesson_date < ?`, date)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func scanAttendances(rows *sql.Rows) ([]domain.Attendance, error) {
	var out []domain.Attendance
	for rows.Next() {
		a, err := scanAttendance(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
