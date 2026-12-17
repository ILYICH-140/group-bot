package models

type Student struct {
	ID              int64
	TelegramID      int64
	FullName        string
	Role            string
	IsTrusted       bool
	IsIll           bool   // Длительный больничный
	RemindEnabled   bool   // Утренняя напоминалка в 08:00
	PhysicsAnswers  int    // Ответы по физике (текущая тема)
	HistoryAnswers  int    // Ответы по истории (текущая тема)
	WarnedOnce      bool   // Устаревшее поле (оставлено для совместимости схемы, не используется)
	Strikes         int    // Текущее количество страйков (0..3)
	LastViolationAt string // RFC3339 дата последнего страйка
	LastMorningMsg  int    // ID последнего утреннего сообщения
}

type Queue struct {
	ID         int64
	Title      string
	LessonDate string // YYYY-MM-DD
	PairNumber int
	ChatID     int64
	TopicID    int
	MessageID  int
	IsOpen     bool
	OpenAt     string
}

type QueueEntry struct {
	ID         int64
	QueueID    int64
	StudentID  int64
	Position   int
	PartnerID  *int64
	IsAnswered bool
	JoinedAt   string
}

type Attendance struct {
	ID            int64
	StudentID     int64
	LessonDate    string
	Status        string // "present", "partial", "absent", "ill"
	AttendedPairs string
	MarkedBy      string // "self", "admin", "auto"
	UpdatedAt     string
}
