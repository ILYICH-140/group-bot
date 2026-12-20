package domain

type Queue struct {
	ID         int64
	GroupID    int64
	Title      string
	LessonDate string // YYYY-MM-DD
	PairNumber int    // 1..6
	ChatID     int64
	TopicID    int
	MessageID  int
	IsOpen     bool
	OpenAt     string // "YYYY-MM-DD HH:MM" или ""
}

// IsScheduled — очередь запланирована на автооткрытие.
func (q Queue) IsScheduled() bool {
	return !q.IsOpen && q.OpenAt != ""
}

// CanJoin — можно ли сейчас записаться.
func (q Queue) CanJoin() error {
	if !q.IsOpen {
		return ErrQueueClosed
	}
	return nil
}

type QueueEntry struct {
	ID        int64
	QueueID   int64
	StudentID int64
	SortKey   int64
}
