package database

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"group-bot/internal/models"
)

func SetSetting(db *sql.DB, key, value string) error {
	query := `INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value;`
	_, err := db.Exec(query, key, value)
	return err
}

func GetSetting(db *sql.DB, key string) (string, error) {
	var val string
	err := db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return val, err
}

// CreateQueue создаёт новую очередь (сразу открытую или закрытую до времени openAt)
func CreateQueue(db *sql.DB, title, date string, pairNum int, chatID int64, topicID int, openAt string) (int64, error) {
	isOpen := 1
	if openAt != "" {
		isOpen = 0
	}
	query := `INSERT INTO queues (title, lesson_date, pair_number, chat_id, topic_id, is_open, open_at) VALUES (?, ?, ?, ?, ?, ?, ?)`
	res, err := db.Exec(query, title, date, pairNum, chatID, topicID, isOpen, openAt)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func UpdateQueueMessageID(db *sql.DB, queueID int64, messageID int) error {
	_, err := db.Exec(`UPDATE queues SET message_id = ? WHERE id = ?`, messageID, queueID)
	return err
}

func GetQueueByID(db *sql.DB, queueID int64) (*models.Queue, error) {
	var q models.Queue
	err := db.QueryRow(`SELECT id, title, lesson_date, pair_number, chat_id, topic_id, message_id, is_open, open_at FROM queues WHERE id = ?`, queueID).
		Scan(&q.ID, &q.Title, &q.LessonDate, &q.PairNumber, &q.ChatID, &q.TopicID, &q.MessageID, &q.IsOpen, &q.OpenAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &q, err
}

func GetRecentQueues(db *sql.DB) ([]models.Queue, error) {
	rows, err := db.Query(`SELECT id, title, lesson_date, pair_number, chat_id, topic_id, message_id, is_open, open_at FROM queues ORDER BY id DESC LIMIT 10`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.Queue
	for rows.Next() {
		var q models.Queue
		if err := rows.Scan(&q.ID, &q.Title, &q.LessonDate, &q.PairNumber, &q.ChatID, &q.TopicID, &q.MessageID, &q.IsOpen, &q.OpenAt); err != nil {
			return nil, err
		}
		list = append(list, q)
	}
	return list, rows.Err()
}

func ToggleQueueOpen(db *sql.DB, queueID int64) error {
	_, err := db.Exec(`UPDATE queues SET is_open = NOT is_open, open_at = '' WHERE id = ?`, queueID)
	return err
}

func GetQueuesReadyToOpen(db *sql.DB, nowStr string) ([]models.Queue, error) {
	rows, err := db.Query(`SELECT id, title, lesson_date, pair_number, chat_id, topic_id, message_id, is_open, open_at FROM queues WHERE is_open = 0 AND open_at != '' AND open_at <= ?`, nowStr)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.Queue
	for rows.Next() {
		var q models.Queue
		if err := rows.Scan(&q.ID, &q.Title, &q.LessonDate, &q.PairNumber, &q.ChatID, &q.TopicID, &q.MessageID, &q.IsOpen, &q.OpenAt); err != nil {
			return nil, err
		}
		list = append(list, q)
	}
	return list, rows.Err()
}

func MarkQueueOpened(db *sql.DB, queueID int64) error {
	_, err := db.Exec(`UPDATE queues SET is_open = 1, open_at = '' WHERE id = ?`, queueID)
	return err
}

func JoinQueue(db *sql.DB, queueID, studentID int64) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var count int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM queue_entries WHERE queue_id = ? AND student_id = ?`, queueID, studentID).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("ты уже записан в эту очередь")
	}

	var maxPos sql.NullInt64
	if err := tx.QueryRow(`SELECT MAX(position) FROM queue_entries WHERE queue_id = ?`, queueID).Scan(&maxPos); err != nil {
		return err
	}
	nextPos := int(maxPos.Int64) + 1

	nowStr := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec(`INSERT INTO queue_entries (queue_id, student_id, position, joined_at) VALUES (?, ?, ?, ?)`, queueID, studentID, nextPos, nowStr); err != nil {
		return err
	}

	return tx.Commit()
}

func LeaveQueue(db *sql.DB, queueID, studentID int64) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var pos int
	err = tx.QueryRow(`SELECT position FROM queue_entries WHERE queue_id = ? AND student_id = ?`, queueID, studentID).Scan(&pos)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("тебя нет в этой очереди")
	}
	if err != nil {
		return err
	}

	if _, err := tx.Exec(`DELETE FROM queue_entries WHERE queue_id = ? AND student_id = ?`, queueID, studentID); err != nil {
		return err
	}

	if _, err := tx.Exec(`UPDATE queue_entries SET position = position - 1 WHERE queue_id = ? AND position > ?`, queueID, pos); err != nil {
		return err
	}

	return tx.Commit()
}

type QueueParticipant struct {
	EntryID    int64
	StudentID  int64
	TelegramID int64
	FullName   string
	Position   int
	IsPresent  bool
	JoinedAt   string
}

// GetQueueParticipants теперь делает ОДИН запрос: посещаемость подтягивается через LEFT JOIN,
// а не отдельным запросом на каждого участника.
func GetQueueParticipants(db *sql.DB, q *models.Queue) ([]QueueParticipant, error) {
	query := `
	SELECT qe.id, s.id, s.telegram_id, s.full_name, qe.position, qe.joined_at,
	       s.is_trusted, s.is_ill,
	       a.status, a.attended_pairs
	FROM queue_entries qe
	JOIN students s ON s.id = qe.student_id
	LEFT JOIN attendance a ON a.student_id = qe.student_id AND a.lesson_date = ?
	WHERE qe.queue_id = ?
	ORDER BY qe.position ASC`

	rows, err := db.Query(query, q.LessonDate, q.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []QueueParticipant
	for rows.Next() {
		var p QueueParticipant
		var isTrusted, isIll bool
		var status, pairs sql.NullString
		if err := rows.Scan(&p.EntryID, &p.StudentID, &p.TelegramID, &p.FullName, &p.Position, &p.JoinedAt, &isTrusted, &isIll, &status, &pairs); err != nil {
			return nil, err
		}

		if isIll {
			p.IsPresent = false
		} else {
			p.IsPresent = checkStudentPresenceByStatus(isTrusted, status, pairs, q.PairNumber)
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

func checkStudentPresenceByStatus(isTrusted bool, status, pairs sql.NullString, pairNum int) bool {
	if !status.Valid || status.String == "" {
		return isTrusted
	}
	switch status.String {
	case "present":
		return true
	case "absent", "ill":
		return false
	case "partial":
		if !pairs.Valid {
			return false
		}
		pairStr := fmt.Sprintf("%d", pairNum)
		for _, p := range strings.Split(pairs.String, ",") {
			if strings.TrimSpace(p) == pairStr {
				return true
			}
		}
		return false
	}
	return isTrusted
}

// GetOpenQueuesByDate возвращает все открытые очереди на указанную дату
func GetOpenQueuesByDate(db *sql.DB, date string) ([]models.Queue, error) {
	rows, err := db.Query(`SELECT id, title, lesson_date, pair_number, chat_id, topic_id, message_id, is_open, open_at FROM queues WHERE lesson_date = ? AND is_open = 1`, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.Queue
	for rows.Next() {
		var q models.Queue
		if err := rows.Scan(&q.ID, &q.Title, &q.LessonDate, &q.PairNumber, &q.ChatID, &q.TopicID, &q.MessageID, &q.IsOpen, &q.OpenAt); err != nil {
			return nil, err
		}
		list = append(list, q)
	}
	return list, rows.Err()
}

// DeleteQueue удаляет очередь и все её записи в одной транзакции.
func DeleteQueue(db *sql.DB, queueID int64) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM queue_entries WHERE queue_id = ?`, queueID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM queues WHERE id = ?`, queueID); err != nil {
		return err
	}
	return tx.Commit()
}

// RemoveEntryByID удаляет конкретную запись из очереди и сдвигает остальных вверх
func RemoveEntryByID(db *sql.DB, queueID, entryID int64) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var pos int
	if err := tx.QueryRow(`SELECT position FROM queue_entries WHERE id = ?`, entryID).Scan(&pos); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM queue_entries WHERE id = ?`, entryID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE queue_entries SET position = position - 1 WHERE queue_id = ? AND position > ?`, queueID, pos); err != nil {
		return err
	}
	return tx.Commit()
}

// SkipOnePosition меняет студента местами со следующим участником в очереди (пропустить 1 место)
func SkipOnePosition(db *sql.DB, queueID, studentID int64) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var pos int
	err = tx.QueryRow(`SELECT position FROM queue_entries WHERE queue_id = ? AND student_id = ?`, queueID, studentID).Scan(&pos)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("тебя нет в этой очереди")
	}
	if err != nil {
		return err
	}

	// Ищем того, кто стоит сразу за ним (pos + 1)
	var nextEntryID int64
	err = tx.QueryRow(`SELECT id FROM queue_entries WHERE queue_id = ? AND position = ?`, queueID, pos+1).Scan(&nextEntryID)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("ты и так стоишь последним в очереди")
	}
	if err != nil {
		return err
	}

	// Меняем позиции местами
	if _, err := tx.Exec(`UPDATE queue_entries SET position = ? WHERE id = ?`, pos, nextEntryID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE queue_entries SET position = ? WHERE queue_id = ? AND student_id = ?`, pos+1, queueID, studentID); err != nil {
		return err
	}

	return tx.Commit()
}

type StudentQueueInfo struct {
	QueueID    int64
	Title      string
	LessonDate string
	PairNumber int
	Position   int
	TotalCount int
}

// GetStudentActiveQueues возвращает все открытые очереди, в которых сейчас записан студент
func GetStudentActiveQueues(db *sql.DB, studentID int64) ([]StudentQueueInfo, error) {
	query := `
	SELECT q.id, q.title, q.lesson_date, q.pair_number, qe.position,
	       (SELECT COUNT(*) FROM queue_entries WHERE queue_id = q.id) AS total_count
	FROM queue_entries qe
	JOIN queues q ON q.id = qe.queue_id
	WHERE qe.student_id = ? AND q.is_open = 1
	ORDER BY q.lesson_date ASC, q.pair_number ASC`

	rows, err := db.Query(query, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []StudentQueueInfo
	for rows.Next() {
		var item StudentQueueInfo
		if err := rows.Scan(&item.QueueID, &item.Title, &item.LessonDate, &item.PairNumber, &item.Position, &item.TotalCount); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}
