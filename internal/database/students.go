package database

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"group-bot/internal/models"
)

func GetStudentByTelegramID(db *sql.DB, tgID int64) (*models.Student, error) {
	query := `SELECT id, telegram_id, full_name, role, is_trusted, physics_answers, history_answers FROM students WHERE telegram_id = ?`
	row := db.QueryRow(query, tgID)

	var s models.Student
	err := row.Scan(&s.ID, &s.TelegramID, &s.FullName, &s.Role, &s.IsTrusted, &s.PhysicsAnswers, &s.HistoryAnswers)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &s, nil
}

type seedStudent struct {
	Name string `json:"name"`
	ID   int64  `json:"id"`
}

func SeedStudents(db *sql.DB, adminID int64, deputyID int64) error {
	var rawData []byte
	var err error

	if envJSON := os.Getenv("STUDENTS_JSON"); envJSON != "" {
		rawData = []byte(envJSON)
	} else {
		rawData, err = os.ReadFile("students.json")
		if err != nil {
			return nil // В облаке Render список уже загружен в Turso
		}
	}

	var group []seedStudent
	if err := json.Unmarshal(rawData, &group); err != nil {
		return fmt.Errorf("ошибка парсинга списка студентов: %w", err)
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	query := `INSERT OR IGNORE INTO students (telegram_id, full_name, role) VALUES (?, ?, ?)`
	for _, s := range group {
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
	query := `SELECT id, telegram_id, full_name, role, is_trusted, physics_answers, history_answers FROM students ORDER BY full_name ASC`
	rows, err := db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.Student
	for rows.Next() {
		var s models.Student
		if err := rows.Scan(&s.ID, &s.TelegramID, &s.FullName, &s.Role, &s.IsTrusted, &s.PhysicsAnswers, &s.HistoryAnswers); err != nil {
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
