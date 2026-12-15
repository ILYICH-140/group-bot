package database

import (
	"database/sql"
	"errors"
	"time"

	"group-bot/internal/models"
)

// SetAttendance сохраняет или обновляет отметку посещаемости студента на конкретную дату
func SetAttendance(db *sql.DB, studentID int64, date string, status string, pairs string, markedBy string) error {
	nowStr := time.Now().UTC().Format(time.RFC3339)
	query := `
	INSERT INTO attendance (student_id, lesson_date, status, attended_pairs, marked_by, updated_at)
	VALUES (?, ?, ?, ?, ?, ?)
	ON CONFLICT(student_id, lesson_date) DO UPDATE SET
		status = excluded.status,
		attended_pairs = excluded.attended_pairs,
		marked_by = excluded.marked_by,
		updated_at = excluded.updated_at;
	`
	_, err := db.Exec(query, studentID, date, status, pairs, markedBy, nowStr)
	return err
}

// GetAttendance возвращает отметку студента на конкретную дату (или nil, если ещё не отмечался)
func GetAttendance(db *sql.DB, studentID int64, date string) (*models.Attendance, error) {
	query := `SELECT id, student_id, lesson_date, status, attended_pairs, marked_by, updated_at FROM attendance WHERE student_id = ? AND lesson_date = ?`
	row := db.QueryRow(query, studentID, date)

	var a models.Attendance
	err := row.Scan(&a.ID, &a.StudentID, &a.LessonDate, &a.Status, &a.AttendedPairs, &a.MarkedBy, &a.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &a, nil
}

// DeleteAttendance полностью удаляет отметку студента на указанную дату (для кнопки «Сбросить отметку»)
func DeleteAttendance(db *sql.DB, studentID int64, date string) error {
	_, err := db.Exec(`DELETE FROM attendance WHERE student_id = ? AND lesson_date = ?`, studentID, date)
	return err
}

// ClearIllAttendance удаляет отметку больничного на указанную дату при выздоровлении
func ClearIllAttendance(db *sql.DB, studentID int64, date string) error {
	_, err := db.Exec(`DELETE FROM attendance WHERE student_id = ? AND lesson_date = ? AND status = 'ill'`, studentID, date)
	return err
}

// GetAttendanceRange возвращает все отметки за период [startDate, endDate] включительно
func GetAttendanceRange(db *sql.DB, startDate, endDate string) ([]models.Attendance, error) {
	query := `SELECT id, student_id, lesson_date, status, attended_pairs, marked_by, updated_at FROM attendance WHERE lesson_date >= ? AND lesson_date <= ?`
	rows, err := db.Query(query, startDate, endDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.Attendance
	for rows.Next() {
		var a models.Attendance
		if err := rows.Scan(&a.ID, &a.StudentID, &a.LessonDate, &a.Status, &a.AttendedPairs, &a.MarkedBy, &a.UpdatedAt); err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, rows.Err()
}
