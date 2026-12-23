package application

import (
	"context"
	"time"

	"group-bot/internal/domain"
)

type Deps struct {
	Groups     GroupRepo
	Students   StudentRepo
	Invites    InviteRepo
	Queues     QueueRepo
	Entries    QueueEntryRepo
	Attendance AttendanceRepo
	Settings   SettingsRepo
	Notifier   Notifier
	Messenger  QueueMessenger
	Clock      Clock
	Codes      InviteCodeGen
	OwnerID    int64
	Morning    MorningSender
}

type Service struct {
	groups     GroupRepo
	students   StudentRepo
	invites    InviteRepo
	queues     QueueRepo
	entries    QueueEntryRepo
	attendance AttendanceRepo
	settings   SettingsRepo
	notifier   Notifier
	messenger  QueueMessenger
	clock      Clock
	codes      InviteCodeGen
	ownerID    int64
	morning    MorningSender
}

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }

func New(d Deps) *Service {
	if d.Clock == nil {
		d.Clock = systemClock{}
	}
	return &Service{
		groups:     d.Groups,
		students:   d.Students,
		invites:    d.Invites,
		queues:     d.Queues,
		entries:    d.Entries,
		attendance: d.Attendance,
		settings:   d.Settings,
		notifier:   d.Notifier,
		messenger:  d.Messenger,
		clock:      d.Clock,
		codes:      d.Codes,
		ownerID:    d.OwnerID,
		morning:    d.Morning,
	}
}

func (s *Service) Now() time.Time          { return s.clock.Now() }
func (s *Service) now() time.Time          { return s.clock.Now() }
func (s *Service) IsOwner(tgID int64) bool { return s.ownerID != 0 && tgID == s.ownerID }

func (s *Service) actor(ctx context.Context, groupID, tgID int64) (domain.Student, error) {
	return s.students.GetByTelegram(ctx, groupID, tgID)
}

func (s *Service) FindStudentsByTelegram(ctx context.Context, tgID int64) ([]domain.Student, error) {
	return s.students.FindByTelegram(ctx, tgID)
}

func (s *Service) studentByTelegram(ctx context.Context, tgID int64) (domain.Student, error) {
	list, err := s.students.FindByTelegram(ctx, tgID)
	if err != nil {
		return domain.Student{}, err
	}
	switch len(list) {
	case 0:
		return domain.Student{}, domain.ErrStudentNotFound
	case 1:
		return list[0], nil
	default:
		return domain.Student{}, domain.ErrMultipleMemberships
	}
}

// ==== Экспорт для delivery ====

func (s *Service) StudentByTelegram(ctx context.Context, tgID int64) (domain.Student, error) {
	return s.studentByTelegram(ctx, tgID)
}

func (s *Service) StudentByID(ctx context.Context, id int64) (domain.Student, error) {
	return s.students.GetByID(ctx, id)
}

func (s *Service) StudentsByGroup(ctx context.Context, groupID int64) ([]domain.Student, error) {
	return s.students.ListByGroup(ctx, groupID)
}

func (s *Service) Group(ctx context.Context, id int64) (domain.Group, error) {
	return s.groups.Get(ctx, id)
}

func (s *Service) Groups(ctx context.Context) ([]domain.Group, error) {
	return s.groups.List(ctx)
}

func (s *Service) Setting(ctx context.Context, groupID int64, key string) (string, error) {
	return s.settings.Get(ctx, groupID, key)
}

func (s *Service) SetSetting(ctx context.Context, groupID int64, key, value string) error {
	return s.settings.Set(ctx, groupID, key, value)
}

func (s *Service) GetAttendance(ctx context.Context, studentID int64, date string) (domain.Attendance, bool, error) {
	return s.attendance.Get(ctx, studentID, date)
}
