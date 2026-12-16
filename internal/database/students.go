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

// RecordTrustedViolation фиксирует пропуск без отметки: 1-й раз в жизни — предупреждение, далее 1..3 страйка и снятие статуса
func RecordTrustedViolation(db *sql.DB, studentID int64) (action string, strikes int, err error) {
	var warnedOnce bool
	var curStrikes int
	err = db.QueryRow(`SELECT warned_once, strikes FROM students WHERE id = ?`, studentID).Scan(&warnedOnce, &curStrikes)
	if err != nil {
		return "", 0, err
	}

	nowStr := time.Now().UTC().Format(time.RFC3339)

	// 1-е нарушение в жизни: устное предупреждение без страйка
	if !warnedOnce {
		_, err = db.Exec(`UPDATE students SET warned_once = 1, last_violation_at = ? WHERE id = ?`, nowStr, studentID)
		return "warn", 0, err
	}

	// Последующие нарушения: +1 страйк
	newStrikes := curStrikes + 1
	if newStrikes >= 3 {
		// 3-й страйк: снимаем статус "Надёжный" и обнуляем только страйки (warned_once остаётся 1 навсегда)
		_, err = db.Exec(`UPDATE students SET is_trusted = 0, strikes = 0, last_violation_at = '' WHERE id = ?`, studentID)
		return "revoked", 3, err
	}

	_, err = db.Exec(`UPDATE students SET strikes = ?, last_violation_at = ? WHERE id = ?`, newStrikes, nowStr, studentID)
	return "strike", newStrikes, err
}

// ResetExpiredStrikes обнуляет страйки, если прошло >= 14 дней с последнего нарушения (пожизненное предупреждение сохраняется)
func ResetExpiredStrikes(db *sql.DB) error {
	cutoff := time.Now().UTC().AddDate(0, 0, -14).Format(time.RFC3339)
	_, err := db.Exec(`
		UPDATE students
		SET strikes = 0, last_violation_at = ''
		WHERE strikes > 0 AND last_violation_at != '' AND last_violation_at <= ?
	`, cutoff)
	return err
}

// UpdateLastMorningMsg сохраняет ID последнего утреннего сообщения для тихого редактирования
func UpdateLastMorningMsg(db *sql.DB, studentID int64, msgID int) error {
	_, err := db.Exec(`UPDATE students SET last_morning_msg = ? WHERE id = ?`, msgID, studentID)
	return err
}
