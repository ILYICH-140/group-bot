package application

import (
	"context"
	"sort"
	"strings"
	"time"

	"group-bot/internal/domain"
)

type CreateQueueInput struct {
	GroupID    int64
	ActorTG    int64
	Title      string
	LessonDate string
	PairNumber int
	OpenAt     string
}

func (s *Service) CreateQueue(ctx context.Context, in CreateQueueInput) (domain.Queue, error) {
	actor, err := s.actor(ctx, in.GroupID, in.ActorTG)
	if err != nil {
		return domain.Queue{}, err
	}
	if !actor.CanManage() {
		return domain.Queue{}, domain.ErrUnauthorized
	}
	title := strings.TrimSpace(in.Title)
	if len([]rune(title)) < 2 {
		return domain.Queue{}, domain.ErrInvalidTitle
	}
	if !domain.IsValidPair(in.PairNumber) {
		return domain.Queue{}, domain.ErrInvalidPairNum
	}
	if _, err := time.Parse("2006-01-02", in.LessonDate); err != nil {
		return domain.Queue{}, domain.ErrInvalidDate
	}
	group, err := s.groups.Get(ctx, in.GroupID)
	if err != nil {
		return domain.Queue{}, err
	}
	if !group.HasTopic() {
		return domain.Queue{}, domain.ErrTopicNotSet
	}

	isOpen := in.OpenAt == ""
	created, err := s.queues.Create(ctx, domain.Queue{
		GroupID:    in.GroupID,
		Title:      title,
		LessonDate: in.LessonDate,
		PairNumber: in.PairNumber,
		ChatID:     group.ChatID,
		TopicID:    group.TopicID,
		IsOpen:     isOpen,
		OpenAt:     in.OpenAt,
	})
	if err != nil {
		return domain.Queue{}, err
	}

	if view, err := s.buildQueueView(ctx, created); err == nil && s.messenger != nil {
		if msgID, err := s.messenger.PublishQueue(ctx, view); err == nil && msgID != 0 {
			_ = s.queues.SetMessageID(ctx, created.ID, msgID)
			created.MessageID = msgID
		}
	}
	return created, nil
}

func (s *Service) JoinQueue(ctx context.Context, queueID, tgID int64) (int, error) {
	q, err := s.queues.Get(ctx, queueID)
	if err != nil {
		return 0, err
	}
	if err := q.CanJoin(); err != nil {
		return 0, err
	}
	st, err := s.students.GetByTelegram(ctx, q.GroupID, tgID)
	if err != nil {
		return 0, err
	}
	if _, err := s.entries.Add(ctx, q.ID, st.ID); err != nil {
		return 0, err
	}
	pos, err := s.entries.Position(ctx, q.ID, st.ID)
	if err != nil {
		return 0, err
	}
	s.refreshQueue(ctx, q)
	return pos, nil
}

func (s *Service) LeaveQueue(ctx context.Context, queueID, tgID int64) (bool, error) {
	q, err := s.queues.Get(ctx, queueID)
	if err != nil {
		return false, err
	}
	st, err := s.students.GetByTelegram(ctx, q.GroupID, tgID)
	if err != nil {
		return false, err
	}
	removed, err := s.entries.Remove(ctx, q.ID, st.ID)
	if err != nil {
		return false, err
	}
	if removed {
		s.refreshQueue(ctx, q)
	}
	return removed, nil
}

func (s *Service) SkipQueue(ctx context.Context, queueID, tgID int64) (int, error) {
	q, err := s.queues.Get(ctx, queueID)
	if err != nil {
		return 0, err
	}
	st, err := s.students.GetByTelegram(ctx, q.GroupID, tgID)
	if err != nil {
		return 0, err
	}
	if err := s.entries.SkipWithNext(ctx, q.ID, st.ID); err != nil {
		return 0, err
	}
	pos, _ := s.entries.Position(ctx, q.ID, st.ID)
	s.refreshQueue(ctx, q)
	return pos, nil
}

func (s *Service) KickFromQueue(ctx context.Context, queueID, entryID, actorTG int64) error {
	q, err := s.queues.Get(ctx, queueID)
	if err != nil {
		return err
	}
	actor, err := s.actor(ctx, q.GroupID, actorTG)
	if err != nil {
		return err
	}
	if !actor.CanManage() {
		return domain.ErrUnauthorized
	}
	if err := s.entries.RemoveByID(ctx, entryID); err != nil {
		return err
	}
	s.refreshQueue(ctx, q)
	return nil
}

func (s *Service) ToggleQueue(ctx context.Context, queueID, actorTG int64) (domain.Queue, error) {
	q, err := s.queues.Get(ctx, queueID)
	if err != nil {
		return domain.Queue{}, err
	}
	actor, err := s.actor(ctx, q.GroupID, actorTG)
	if err != nil {
		return domain.Queue{}, err
	}
	if !actor.CanManage() {
		return domain.Queue{}, domain.ErrUnauthorized
	}
	newOpen := !q.IsOpen
	if err := s.queues.SetOpen(ctx, q.ID, newOpen); err != nil {
		return domain.Queue{}, err
	}
	q.IsOpen = newOpen
	q.OpenAt = ""
	s.refreshQueue(ctx, q)
	return q, nil
}

func (s *Service) DeleteQueue(ctx context.Context, queueID, actorTG int64) error {
	q, err := s.queues.Get(ctx, queueID)
	if err != nil {
		return err
	}
	actor, err := s.actor(ctx, q.GroupID, actorTG)
	if err != nil {
		return err
	}
	if !actor.CanManage() {
		return domain.ErrUnauthorized
	}
	if q.MessageID != 0 && s.messenger != nil {
		_ = s.messenger.DeleteQueueMessage(ctx, q.ChatID, q.MessageID)
	}
	_ = s.entries.RemoveByQueue(ctx, q.ID)
	return s.queues.Delete(ctx, q.ID)
}

func (s *Service) ListQueues(ctx context.Context, groupID int64, limit int) ([]domain.Queue, error) {
	return s.queues.ListByGroup(ctx, groupID, limit)
}

func (s *Service) QueueView(ctx context.Context, queueID int64) (QueueView, error) {
	q, err := s.queues.Get(ctx, queueID)
	if err != nil {
		return QueueView{}, err
	}
	return s.buildQueueView(ctx, q)
}

func (s *Service) OpenReadyQueues(ctx context.Context, now time.Time) error {
	nowMSK := now.In(domain.MSK()).Format("2006-01-02 15:04")
	list, err := s.queues.ListReadyToOpen(ctx, nowMSK)
	if err != nil {
		return err
	}
	for _, q := range list {
		if err := s.queues.MarkOpened(ctx, q.ID); err != nil {
			continue
		}
		q.IsOpen = true
		q.OpenAt = ""
		s.refreshQueue(ctx, q)
	}
	return nil
}

func (s *Service) refreshQueuesForDate(ctx context.Context, groupID int64, date string) {
	list, err := s.queues.ListOpenByDate(ctx, groupID, date)
	if err != nil {
		return
	}
	for _, q := range list {
		s.refreshQueue(ctx, q)
	}
}

func (s *Service) refreshQueue(ctx context.Context, q domain.Queue) {
	if s.messenger == nil || q.MessageID == 0 {
		return
	}
	view, err := s.buildQueueView(ctx, q)
	if err != nil {
		return
	}
	_ = s.messenger.EditQueue(ctx, view)
}

func (s *Service) buildQueueView(ctx context.Context, q domain.Queue) (QueueView, error) {
	group, err := s.groups.Get(ctx, q.GroupID)
	if err != nil {
		return QueueView{}, err
	}
	entries, err := s.entries.List(ctx, q.ID)
	if err != nil {
		return QueueView{}, err
	}
	students, err := s.students.ListByGroup(ctx, q.GroupID)
	if err != nil {
		return QueueView{}, err
	}
	byID := make(map[int64]domain.Student, len(students))
	for _, st := range students {
		byID[st.ID] = st
	}
	atts, _ := s.attendance.ListByDate(ctx, q.GroupID, q.LessonDate)
	attByStudent := make(map[int64]*domain.Attendance, len(atts))
	for i := range atts {
		attByStudent[atts[i].StudentID] = &atts[i]
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].SortKey != entries[j].SortKey {
			return entries[i].SortKey < entries[j].SortKey
		}
		return entries[i].ID < entries[j].ID
	})

	lines := make([]QueueLine, 0, len(entries))
	for i, e := range entries {
		st := byID[e.StudentID]
		lines = append(lines, QueueLine{
			EntryID:    e.ID,
			Position:   i + 1,
			StudentID:  st.ID,
			TelegramID: st.TelegramID,
			Username:   st.Username,
			FullName:   st.FullName,
			IsPresent:  domain.StudentIsPresent(st, attByStudent[st.ID], q.PairNumber),
		})
	}
	return QueueView{Group: group, Queue: q, Lines: lines}, nil
}

// QueuePosition возвращает позицию студента в очереди или 0, если он не в очереди.
func (s *Service) QueuePosition(ctx context.Context, queueID, tgID int64) (int, error) {
	q, err := s.queues.Get(ctx, queueID)
	if err != nil {
		return 0, err
	}
	st, err := s.students.GetByTelegram(ctx, q.GroupID, tgID)
	if err != nil {
		return 0, err
	}
	pos, err := s.entries.Position(ctx, q.ID, st.ID)
	if err != nil {
		return 0, nil // не в очереди — не ошибка
	}
	return pos, nil
}
