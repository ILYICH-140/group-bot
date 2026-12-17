package database

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	"group-bot/internal/config"
	"group-bot/internal/models"
)

func GetStudentByTelegramID(db *sql.DB, tgID int64) (*models.Student, error) {
	query := `SELECT id, telegram_id, full_name, role, is_trusted, is_ill, remind_enabled, physics_answers, history_answers, warned_once, strikes, last_violation_at, last_morning_msg FROM students WHERE telegram_id = ?`
	row := db.QueryRow(query, tgID)

	var s models.Student
	err := row.Scan(&s.ID, &s.TelegramID, &s.FullName, &s.Role, &s.IsTrusted, &s.IsIll, &s.RemindEnabled, &s.PhysicsAnswers, &s.HistoryAnswers, &s.WarnedOnce, &s.Strikes, &s.LastViolationAt, &s.LastMorningMsg)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &s, nil
}

// SeedStudents добавляет студентов одним batch-запросом (1 round-trip к Turso вместо 31).
func SeedStudents(db *sql.DB, students []config.SeedStudent, adminID int64, deputyID int64) error {
	if len(students) == 0 {
		return nil
	}

	var sb strings.Builder
	sb.WriteString("INSERT OR IGNORE INTO students (telegram_id, full_name, role) VALUES ")
	args := make([]any, 0, len(students)*3)

	for i, s := range students {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString("(?, ?, ?)")

		role := "student"
		if s.ID == adminID || (deputyID != 0 && s.ID == deputyID) {
			role = "admin"
		}
		args = append(args, s.ID, s.Name, role)
	}

	_, err := db.Exec(sb.String(), args...)
	return err
}

func GetAllStudents(db *sql.DB) ([]models.Student, error) {
	query := `SELECT id, telegram_id, full_name, role, is_trusted, is_ill, remind_enabled, physics_answers, history_answers, warned_once, strikes, last_violation_at, last_morning_msg FROM students ORDER BY full_name ASC`
	rows, err := db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.Student
	for rows.Next() {
		var s models.Student
		if err := rows.Scan(&s.ID, &s.TelegramID, &s.FullName, &s.Role, &s.IsTrusted, &s.IsIll, &s.RemindEnabled, &s.PhysicsAnswers, &s.HistoryAnswers, &s.WarnedOnce, &s.Strikes, &s.LastViolationAt, &s.LastMorningMsg); err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, rows.Err()
}

func ToggleTrusted(db *sql.DB, studentID int64) error {
	_, err := db.Exec(`UPDATE students SET is_trusted = NOT is_trusted, strikes = 0, last_violation_at = '' WHERE id = ?`, studentID)
	return err
}

func AddSubjectAnswer(db *sql.DB, studentID int64, subject string, delta int) error {
	col := "history_answers"
	if subject == "physics" {
		col = "physics_answers"
	}
	query := `UPDATE students SET ` + col + ` = MAX(0, ` + col + ` + ?) WHERE id = ?`
	_, err := db.Exec(query, delta, studentID)
	return err
}

func ResetSubjectAnswers(db *sql.DB, subject string) error {
	col := "history_answers"
	if subject == "physics" {
		col = "physics_answers"
	}
	_, err := db.Exec(`UPDATE students SET ` + col + ` = 0`)
	return err
}

func CreateStudent(db *sql.DB, tgID int64, fullName string, role string) error {
	query := `INSERT OR IGNORE INTO students (telegram_id, full_name, role) VALUES (?, ?, ?)`
	_, err := db.Exec(query, tgID, fullName, role)
	return err
}

func ToggleIll(db *sql.DB, studentID int64) error {
	_, err := db.Exec(`UPDATE students SET is_ill = NOT is_ill WHERE id = ?`, studentID)
	return err
}

func ToggleRemind(db *sql.DB, studentID int64) error {
	_, err := db.Exec(`UPDATE students SET remind_enabled = NOT remind_enabled WHERE id = ?`, studentID)
	return err
}

// AddStrike выписывает страйк надёжному студенту (без первого предупреждения).
// Возвращает новое количество страйков и флаг снятия статуса при 3-м страйке.
func AddStrike(db *sql.DB, studentID int64) (strikes int, revoked bool, err error) {
	var isTrusted bool
	var curStrikes int
	err = db.QueryRow(`SELECT is_trusted, strikes FROM students WHERE id = ?`, studentID).Scan(&isTrusted, &curStrikes)
	if err != nil {
		return 0, false, err
	}
	if !isTrusted {
		return curStrikes, false, nil
	}

	nowStr := time.Now().UTC().Format(time.RFC3339)
	newStrikes := curStrikes + 1
	if newStrikes >= 3 {
		_, err = db.Exec(`UPDATE students SET is_trusted = 0, strikes = 0, last_violation_at = '' WHERE id = ?`, studentID)
		return 3, true, err
	}
	_, err = db.Exec(`UPDATE students SET strikes = ?, last_violation_at = ? WHERE id = ?`, newStrikes, nowStr, studentID)
	return newStrikes, false, err
}

// RemoveStrike снимает один страйк (если он есть).
func RemoveStrike(db *sql.DB, studentID int64) (strikes int, err error) {
	var curStrikes int
	err = db.QueryRow(`SELECT strikes FROM students WHERE id = ?`, studentID).Scan(&curStrikes)
	if err != nil {
		return 0, err
	}
	if curStrikes <= 0 {
		return 0, nil
	}
	newStrikes := curStrikes - 1
	if newStrikes == 0 {
		_, err = db.Exec(`UPDATE students SET strikes = 0, last_violation_at = '' WHERE id = ?`, studentID)
	} else {
		_, err = db.Exec(`UPDATE students SET strikes = ? WHERE id = ?`, newStrikes, studentID)
	}
	return newStrikes, err
}

// ResetExpiredStrikes обнуляет страйки, если прошло >= 14 дней с последнего нарушения.
func ResetExpiredStrikes(db *sql.DB) error {
	cutoff := time.Now().UTC().AddDate(0, 0, -14).Format(time.RFC3339)
	_, err := db.Exec(`
		UPDATE students
		SET strikes = 0, last_violation_at = ''
		WHERE strikes > 0 AND last_violation_at != '' AND last_violation_at <= ?
	`, cutoff)
	return err
}

func UpdateLastMorningMsg(db *sql.DB, studentID int64, msgID int) error {
	_, err := db.Exec(`UPDATE students SET last_morning_msg = ? WHERE id = ?`, msgID, studentID)
	return err
}
