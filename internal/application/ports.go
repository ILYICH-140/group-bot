package application

import (
	"context"
	"time"

	"group-bot/internal/domain"
)

type GroupRepo interface {
	Create(ctx context.Context, g domain.Group) (domain.Group, error)
	Get(ctx context.Context, id int64) (domain.Group, error)
	List(ctx context.Context) ([]domain.Group, error)
	SetTopic(ctx context.Context, groupID, chatID int64, topicID int) error
	Delete(ctx context.Context, id int64) error
}

type StudentRepo interface {
	Create(ctx context.Context, s domain.Student) (domain.Student, error)
	GetByID(ctx context.Context, id int64) (domain.Student, error)
	GetByTelegram(ctx context.Context, groupID, tgID int64) (domain.Student, error)
	FindByTelegram(ctx context.Context, tgID int64) ([]domain.Student, error)
	ListByGroup(ctx context.Context, groupID int64) ([]domain.Student, error)
	Update(ctx context.Context, s domain.Student) error
	Delete(ctx context.Context, id int64) error
}

type InviteRepo interface {
	Create(ctx context.Context, inv domain.Invite) (domain.Invite, error)
	GetByCode(ctx context.Context, code string) (domain.Invite, error)
	Consume(ctx context.Context, code string, now time.Time) (domain.Invite, error)
	Revoke(ctx context.Context, code string) error
	DeleteStaleBefore(ctx context.Context, before time.Time) (int64, error)
}

type QueueRepo interface {
	Create(ctx context.Context, q domain.Queue) (domain.Queue, error)
	Get(ctx context.Context, id int64) (domain.Queue, error)
	ListByGroup(ctx context.Context, groupID int64, limit int) ([]domain.Queue, error)
	ListOpenByGroup(ctx context.Context, groupID int64) ([]domain.Queue, error)
	ListOpenByDate(ctx context.Context, groupID int64, date string) ([]domain.Queue, error)
	ListReadyToOpen(ctx context.Context, nowMSK string) ([]domain.Queue, error)
	SetOpen(ctx context.Context, id int64, open bool) error
	MarkOpened(ctx context.Context, id int64) error
	SetMessageID(ctx context.Context, id int64, messageID int) error
	Delete(ctx context.Context, id int64) error
	DeleteClosedBefore(ctx context.Context, before time.Time) (int64, error)
}

type QueueEntryRepo interface {
	Add(ctx context.Context, queueID, studentID int64) (sortKey int64, err error)
	Remove(ctx context.Context, queueID, studentID int64) (removed bool, err error)
	List(ctx context.Context, queueID int64) ([]domain.QueueEntry, error)
	SkipWithNext(ctx context.Context, queueID, studentID int64) error
	RemoveByID(ctx context.Context, entryID int64) error
	Position(ctx context.Context, queueID, studentID int64) (int, error)
	RemoveByQueue(ctx context.Context, queueID int64) error
}

type AttendanceRepo interface {
	Set(ctx context.Context, a domain.Attendance) error
	Get(ctx context.Context, studentID int64, date string) (domain.Attendance, bool, error)
	Delete(ctx context.Context, studentID int64, date string) error
	ClearIll(ctx context.Context, studentID int64, date string) error
	ListByDate(ctx context.Context, groupID int64, date string) ([]domain.Attendance, error)
	ListRangeByGroup(ctx context.Context, groupID int64, from, to string) ([]domain.Attendance, error)
	DeleteBefore(ctx context.Context, date string) (int64, error)
}

type SettingsRepo interface {
	Get(ctx context.Context, groupID int64, key string) (string, error)
	Set(ctx context.Context, groupID int64, key, value string) error
}

type Notifier interface {
	Send(ctx context.Context, tgID int64, text string) error
}

type QueueMessenger interface {
	PublishQueue(ctx context.Context, view QueueView) (messageID int, err error)
	EditQueue(ctx context.Context, view QueueView) error
	DeleteQueueMessage(ctx context.Context, chatID int64, messageID int) error
}

type Clock interface {
	Now() time.Time
}

type InviteCodeGen interface {
	NewCode() (string, error)
}

type MorningButton struct {
	Text         string
	CallbackData string
}

type MorningMessage struct {
	Text    string
	Buttons [][]MorningButton
}

type MorningSender interface {
	SendMorning(ctx context.Context, tgID int64, msg MorningMessage) (int, error)
	EditMorning(ctx context.Context, tgID int64, messageID int, msg MorningMessage) error
}

type QueueLine struct {
	EntryID    int64
	Position   int
	StudentID  int64
	TelegramID int64
	Username   string
	FullName   string
	IsPresent  bool
}

type QueueView struct {
	Group domain.Group
	Queue domain.Queue
	Lines []QueueLine
}
