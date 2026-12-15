package database

import (
	"database/sql"
	"errors"

	"group-bot/internal/models"
)

// SetAttendance сохраняет или обновляет отметку посещаемости студента на конкретную дату
func SetAttendance(db *sql.DB, studentID int64, date string, status string, pairs string) error {
	query := `
	INSERT INTO attendance (student_id, lesson_date, status, attended_pairs)
	VALUES (?, ?, ?, ?)
	ON CONFLICT(student_id, lesson_date) DO UPDATE SET
		status = excluded.status,
		attended_pairs = excluded.attended_pairs;
	`
	_, err := db.Exec(query, studentID, date, status, pairs)
	return err
}

// GetAttendance возвращает отметку студента на конкретную дату (или nil, если ещё не отмечался)
func GetAttendance(db *sql.DB, studentID int64, date string) (*models.Attendance, error) {
	query := `SELECT id, student_id, lesson_date, status, attended_pairs FROM attendance WHERE student_id = ? AND lesson_date = ?`
	row := db.QueryRow(query, studentID, date)

	var a models.Attendance
	err := row.Scan(&a.ID, &a.StudentID, &a.LessonDate, &a.Status, &a.AttendedPairs)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &a, nil
}

// ClearIllAttendance удаляет отметку больничного на указанную дату при выздоровлении
func ClearIllAttendance(db *sql.DB, studentID int64, date string) error {
	_, err := db.Exec(`DELETE FROM attendance WHERE student_id = ? AND lesson_date = ? AND status = 'ill'`, studentID, date)
	return err
}
