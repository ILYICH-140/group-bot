package models

type Student struct {
	ID              int64
	TelegramID      int64
	FullName        string
	Role            string
	IsTrusted       bool
	IsIll           bool   // Длительный больничный (автопроставление отсутствия и отключение напоминаний)
	RemindEnabled   bool   // Утренняя напоминалка в 08:00 (Пн–Сб)
	PhysicsAnswers  int    // Ответы по физике (текущая тема)
	HistoryAnswers  int    // Ответы по истории (текущая тема)
	WarnedOnce      bool   // Было ли первое устное предупреждение без страйка
	Strikes         int    // Текущее количество страйков (0..3)
	LastViolationAt string // RFC3339 дата последнего пропуска без отметки
	LastMorningMsg  int    // ID последнего утреннего сообщения (для тихого редактирования)
}

type Queue struct {
	ID         int64
	Title      string
	LessonDate string // YYYY-MM-DD
	PairNumber int    // Номер пары (1..6)
	ChatID     int64
	TopicID    int
	MessageID  int
	IsOpen     bool
	OpenAt     string // Формат "2006-01-02 15:04" или пусто
}

type QueueEntry struct {
	ID         int64
	QueueID    int64
	StudentID  int64
	Position   int
	PartnerID  *int64
	IsAnswered bool   // Сдал / ответил (для статистики в Excel)
	JoinedAt   string // RFC3339 таймстамп записи в очередь
}

type Attendance struct {
	ID            int64
	StudentID     int64
	LessonDate    string // YYYY-MM-DD
	Status        string // "present", "partial", "absent", "ill"
	AttendedPairs string // "all", "" или "1,2,4"
	MarkedBy      string // "self", "admin", "auto"
	UpdatedAt     string // RFC3339 таймстамп отметки
}
