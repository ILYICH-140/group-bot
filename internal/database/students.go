package database

import (
	"database/sql"
	"errors"

	"group-bot/internal/config"
	"group-bot/internal/models"
)

func GetStudentByTelegramID(db *sql.DB, tgID int64) (*models.Student, error) {
	query := `SELECT id, telegram_id, full_name, role, is_trusted, is_ill, remind_enabled, physics_answers, history_answers FROM students WHERE telegram_id = ?`
	row := db.QueryRow(query, tgID)

	var s models.Student
	err := row.Scan(&s.ID, &s.TelegramID, &s.FullName, &s.Role, &s.IsTrusted, &s.IsIll, &s.RemindEnabled, &s.PhysicsAnswers, &s.HistoryAnswers)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &s, nil
}

func SeedStudents(db *sql.DB, students []config.SeedStudent, adminID int64, deputyID int64) error {
	if len(students) == 0 {
		return nil
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	query := `INSERT OR IGNORE INTO students (telegram_id, full_name, role) VALUES (?, ?, ?)`
	for _, s := range students {
		role := "student"
		if s.ID == adminID || (deputyID != 0 && s.ID == deputyID) {
			role = "admin"
		}
		if _, err := tx.Exec(query, s.ID, s.Name, role); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func GetAllStudents(db *sql.DB) ([]models.Student, error) {
	query := `SELECT id, telegram_id, full_name, role, is_trusted, is_ill, remind_enabled, physics_answers, history_answers FROM students ORDER BY full_name ASC`
	rows, err := db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.Student
	for rows.Next() {
		var s models.Student
		if err := rows.Scan(&s.ID, &s.TelegramID, &s.FullName, &s.Role, &s.IsTrusted, &s.IsIll, &s.RemindEnabled, &s.PhysicsAnswers, &s.HistoryAnswers); err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, rows.Err()
}

func ToggleTrusted(db *sql.DB, studentID int64) error {
	_, err := db.Exec(`UPDATE students SET is_trusted = NOT is_trusted WHERE id = ?`, studentID)
	return err
}

// AddSubjectAnswer изменяет балл по предмету ("physics" или "history") на delta (+1 или -1)
func AddSubjectAnswer(db *sql.DB, studentID int64, subject string, delta int) error {
	col := "history_answers"
	if subject == "physics" {
		col = "physics_answers"
	}
	query := `UPDATE students SET ` + col + ` = MAX(0, ` + col + ` + ?) WHERE id = ?`
	_, err := db.Exec(query, delta, studentID)
	return err
}

// ResetSubjectAnswers обнуляет счётчики всей группы при переходе к новой теме
func ResetSubjectAnswers(db *sql.DB, subject string) error {
	col := "history_answers"
	if subject == "physics" {
		col = "physics_answers"
	}
	_, err := db.Exec(`UPDATE students SET ` + col + ` = 0`)
	return err
}

// CreateStudent добавляет нового студента в базу
func CreateStudent(db *sql.DB, tgID int64, fullName string, role string) error {
	query := `INSERT OR IGNORE INTO students (telegram_id, full_name, role) VALUES (?, ?, ?)`
	_, err := db.Exec(query, tgID, fullName, role)
	return err
}

// ToggleIll включает или выключает длительный режим больничного
func ToggleIll(db *sql.DB, studentID int64) error {
	_, err := db.Exec(`UPDATE students SET is_ill = NOT is_ill WHERE id = ?`, studentID)
	return err
}

// ToggleRemind включает или выключает утреннюю напоминалку в 08:00
func ToggleRemind(db *sql.DB, studentID int64) error {
	_, err := db.Exec(`UPDATE students SET remind_enabled = NOT remind_enabled WHERE id = ?`, studentID)
	return err
}
