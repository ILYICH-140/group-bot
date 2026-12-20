package application

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"group-bot/internal/domain"
)

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

type fakeGroupRepo struct {
	groups map[int64]domain.Group
	nextID int64
}

func newFakeGroupRepo() *fakeGroupRepo {
	return &fakeGroupRepo{groups: map[int64]domain.Group{}}
}
func (r *fakeGroupRepo) Create(_ context.Context, g domain.Group) (domain.Group, error) {
	r.nextID++
	g.ID = r.nextID
	r.groups[g.ID] = g
	return g, nil
}
func (r *fakeGroupRepo) Get(_ context.Context, id int64) (domain.Group, error) {
	g, ok := r.groups[id]
	if !ok {
		return domain.Group{}, domain.ErrGroupNotFound
	}
	return g, nil
}
func (r *fakeGroupRepo) List(_ context.Context) ([]domain.Group, error) {
	out := make([]domain.Group, 0, len(r.groups))
	for _, g := range r.groups {
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}
func (r *fakeGroupRepo) SetTopic(_ context.Context, groupID, chatID int64, topicID int) error {
	g, ok := r.groups[groupID]
	if !ok {
		return domain.ErrGroupNotFound
	}
	g.ChatID, g.TopicID = chatID, topicID
	r.groups[groupID] = g
	return nil
}
func (r *fakeGroupRepo) Delete(_ context.Context, id int64) error {
	delete(r.groups, id)
	return nil
}

type fakeStudentRepo struct {
	students map[int64]domain.Student
	nextID   int64
}

func newFakeStudentRepo() *fakeStudentRepo {
	return &fakeStudentRepo{students: map[int64]domain.Student{}}
}
func (r *fakeStudentRepo) Create(_ context.Context, s domain.Student) (domain.Student, error) {
	r.nextID++
	s.ID = r.nextID
	r.students[s.ID] = s
	return s, nil
}
func (r *fakeStudentRepo) GetByID(_ context.Context, id int64) (domain.Student, error) {
	s, ok := r.students[id]
	if !ok {
		return domain.Student{}, domain.ErrStudentNotFound
	}
	return s, nil
}
func (r *fakeStudentRepo) GetByTelegram(_ context.Context, groupID, tgID int64) (domain.Student, error) {
	for _, s := range r.students {
		if s.GroupID == groupID && s.TelegramID == tgID {
			return s, nil
		}
	}
	return domain.Student{}, domain.ErrStudentNotFound
}
func (r *fakeStudentRepo) FindByTelegram(_ context.Context, tgID int64) ([]domain.Student, error) {
	var out []domain.Student
	for _, s := range r.students {
		if s.TelegramID == tgID {
			out = append(out, s)
		}
	}
	return out, nil
}
func (r *fakeStudentRepo) ListByGroup(_ context.Context, groupID int64) ([]domain.Student, error) {
	var out []domain.Student
	for _, s := range r.students {
		if s.GroupID == groupID {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].FullName < out[j].FullName })
	return out, nil
}
func (r *fakeStudentRepo) Update(_ context.Context, s domain.Student) error {
	r.students[s.ID] = s
	return nil
}
func (r *fakeStudentRepo) Delete(_ context.Context, id int64) error {
	delete(r.students, id)
	return nil
}

type fakeInviteRepo struct {
	invites map[string]domain.Invite
}

func newFakeInviteRepo() *fakeInviteRepo {
	return &fakeInviteRepo{invites: map[string]domain.Invite{}}
}
func (r *fakeInviteRepo) Create(_ context.Context, inv domain.Invite) (domain.Invite, error) {
	r.invites[inv.Code] = inv
	return inv, nil
}
func (r *fakeInviteRepo) GetByCode(_ context.Context, code string) (domain.Invite, error) {
	inv, ok := r.invites[code]
	if !ok {
		return domain.Invite{}, domain.ErrInviteNotFound
	}
	return inv, nil
}
func (r *fakeInviteRepo) Consume(_ context.Context, code string, now time.Time) (domain.Invite, error) {
	inv, ok := r.invites[code]
	if !ok {
		return domain.Invite{}, domain.ErrInviteNotFound
	}
	if err := inv.IsUsable(now); err != nil {
		return domain.Invite{}, err
	}
	inv.UsedCount++
	r.invites[code] = inv
	return inv, nil
}
func (r *fakeInviteRepo) Revoke(_ context.Context, code string) error {
	inv, ok := r.invites[code]
	if !ok {
		return domain.ErrInviteNotFound
	}
	inv.IsRevoked = true
	r.invites[code] = inv
	return nil
}
func (r *fakeInviteRepo) DeleteStaleBefore(_ context.Context, _ time.Time) (int64, error) {
	return 0, nil
}

type fakeQueueRepo struct {
	queues map[int64]domain.Queue
	nextID int64
}

func newFakeQueueRepo() *fakeQueueRepo { return &fakeQueueRepo{queues: map[int64]domain.Queue{}} }
func (r *fakeQueueRepo) Create(_ context.Context, q domain.Queue) (domain.Queue, error) {
	r.nextID++
	q.ID = r.nextID
	r.queues[q.ID] = q
	return q, nil
}
func (r *fakeQueueRepo) Get(_ context.Context, id int64) (domain.Queue, error) {
	q, ok := r.queues[id]
	if !ok {
		return domain.Queue{}, domain.ErrQueueNotFound
	}
	return q, nil
}
func (r *fakeQueueRepo) ListByGroup(_ context.Context, groupID int64, limit int) ([]domain.Queue, error) {
	var out []domain.Queue
	for _, q := range r.queues {
		if q.GroupID == groupID {
			out = append(out, q)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
func (r *fakeQueueRepo) ListOpenByGroup(_ context.Context, groupID int64) ([]domain.Queue, error) {
	var out []domain.Queue
	for _, q := range r.queues {
		if q.GroupID == groupID && q.IsOpen {
			out = append(out, q)
		}
	}
	return out, nil
}
func (r *fakeQueueRepo) ListOpenByDate(_ context.Context, groupID int64, date string) ([]domain.Queue, error) {
	var out []domain.Queue
	for _, q := range r.queues {
		if q.GroupID == groupID && q.LessonDate == date && q.IsOpen {
			out = append(out, q)
		}
	}
	return out, nil
}
func (r *fakeQueueRepo) ListReadyToOpen(_ context.Context, nowMSK string) ([]domain.Queue, error) {
	var out []domain.Queue
	for _, q := range r.queues {
		if !q.IsOpen && q.OpenAt != "" && q.OpenAt <= nowMSK {
			out = append(out, q)
		}
	}
	return out, nil
}
func (r *fakeQueueRepo) SetOpen(_ context.Context, id int64, open bool) error {
	q, ok := r.queues[id]
	if !ok {
		return domain.ErrQueueNotFound
	}
	q.IsOpen = open
	q.OpenAt = ""
	r.queues[id] = q
	return nil
}
func (r *fakeQueueRepo) MarkOpened(_ context.Context, id int64) error {
	q, ok := r.queues[id]
	if !ok {
		return domain.ErrQueueNotFound
	}
	q.IsOpen = true
	q.OpenAt = ""
	r.queues[id] = q
	return nil
}
func (r *fakeQueueRepo) SetMessageID(_ context.Context, id int64, messageID int) error {
	q, ok := r.queues[id]
	if !ok {
		return domain.ErrQueueNotFound
	}
	q.MessageID = messageID
	r.queues[id] = q
	return nil
}
func (r *fakeQueueRepo) Delete(_ context.Context, id int64) error {
	delete(r.queues, id)
	return nil
}
func (r *fakeQueueRepo) DeleteClosedBefore(_ context.Context, _ time.Time) (int64, error) {
	return 0, nil
}

type fakeEntryRepo struct {
	entries []domain.QueueEntry
	nextID  int64
}

func newFakeEntryRepo() *fakeEntryRepo { return &fakeEntryRepo{} }
func (r *fakeEntryRepo) Add(_ context.Context, queueID, studentID int64) (int64, error) {
	for _, e := range r.entries {
		if e.QueueID == queueID && e.StudentID == studentID {
			return 0, domain.ErrAlreadyInQueue
		}
	}
	var maxKey int64
	for _, e := range r.entries {
		if e.QueueID == queueID && e.SortKey > maxKey {
			maxKey = e.SortKey
		}
	}
	r.nextID++
	e := domain.QueueEntry{
		ID:        r.nextID,
		QueueID:   queueID,
		StudentID: studentID,
		SortKey:   maxKey + 1,
	}
	r.entries = append(r.entries, e)
	return e.SortKey, nil
}
func (r *fakeEntryRepo) Remove(_ context.Context, queueID, studentID int64) (bool, error) {
	for i, e := range r.entries {
		if e.QueueID == queueID && e.StudentID == studentID {
			r.entries = append(r.entries[:i], r.entries[i+1:]...)
			return true, nil
		}
	}
	return false, nil
}
func (r *fakeEntryRepo) List(_ context.Context, queueID int64) ([]domain.QueueEntry, error) {
	var out []domain.QueueEntry
	for _, e := range r.entries {
		if e.QueueID == queueID {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SortKey < out[j].SortKey })
	return out, nil
}
func (r *fakeEntryRepo) SkipWithNext(_ context.Context, queueID, studentID int64) error {
	idx := -1
	for i, e := range r.entries {
		if e.QueueID == queueID && e.StudentID == studentID {
			idx = i
			break
		}
	}
	if idx == -1 {
		return domain.ErrNotInQueue
	}
	nextIdx := -1
	for i, e := range r.entries {
		if e.QueueID == queueID && e.SortKey > r.entries[idx].SortKey {
			if nextIdx == -1 || e.SortKey < r.entries[nextIdx].SortKey {
				nextIdx = i
			}
		}
	}
	if nextIdx == -1 {
		return domain.ErrLastInQueue
	}
	r.entries[idx].SortKey, r.entries[nextIdx].SortKey = r.entries[nextIdx].SortKey, r.entries[idx].SortKey
	return nil
}
func (r *fakeEntryRepo) RemoveByID(_ context.Context, entryID int64) error {
	for i, e := range r.entries {
		if e.ID == entryID {
			r.entries = append(r.entries[:i], r.entries[i+1:]...)
			return nil
		}
	}
	return domain.ErrNotInQueue
}
func (r *fakeEntryRepo) Position(_ context.Context, queueID, studentID int64) (int, error) {
	list, _ := r.List(context.Background(), queueID)
	for i, e := range list {
		if e.StudentID == studentID {
			return i + 1, nil
		}
	}
	return 0, domain.ErrNotInQueue
}
func (r *fakeEntryRepo) RemoveByQueue(_ context.Context, queueID int64) error {
	var out []domain.QueueEntry
	for _, e := range r.entries {
		if e.QueueID != queueID {
			out = append(out, e)
		}
	}
	r.entries = out
	return nil
}

type fakeAttendanceRepo struct {
	data map[string]domain.Attendance
}

func newFakeAttendanceRepo() *fakeAttendanceRepo {
	return &fakeAttendanceRepo{data: map[string]domain.Attendance{}}
}
func attKey(studentID int64, date string) string {
	return fmt.Sprintf("%d|%s", studentID, date)
}
func (r *fakeAttendanceRepo) Set(_ context.Context, a domain.Attendance) error {
	r.data[attKey(a.StudentID, a.LessonDate)] = a
	return nil
}
func (r *fakeAttendanceRepo) Get(_ context.Context, studentID int64, date string) (domain.Attendance, bool, error) {
	a, ok := r.data[attKey(studentID, date)]
	return a, ok, nil
}
func (r *fakeAttendanceRepo) Delete(_ context.Context, studentID int64, date string) error {
	delete(r.data, attKey(studentID, date))
	return nil
}
func (r *fakeAttendanceRepo) ClearIll(_ context.Context, studentID int64, date string) error {
	k := attKey(studentID, date)
	if a, ok := r.data[k]; ok && a.Status == domain.StatusIll {
		delete(r.data, k)
	}
	return nil
}
func (r *fakeAttendanceRepo) ListByDate(_ context.Context, _ int64, date string) ([]domain.Attendance, error) {
	var out []domain.Attendance
	for _, a := range r.data {
		if a.LessonDate == date {
			out = append(out, a)
		}
	}
	return out, nil
}
func (r *fakeAttendanceRepo) ListRangeByGroup(_ context.Context, _ int64, from, to string) ([]domain.Attendance, error) {
	var out []domain.Attendance
	for _, a := range r.data {
		if a.LessonDate >= from && a.LessonDate <= to {
			out = append(out, a)
		}
	}
	return out, nil
}
func (r *fakeAttendanceRepo) DeleteBefore(_ context.Context, date string) (int64, error) {
	var n int64
	for k, a := range r.data {
		if a.LessonDate < date {
			delete(r.data, k)
			n++
		}
	}
	return n, nil
}

type fakeSettingsRepo struct {
	data map[string]string
}

func newFakeSettingsRepo() *fakeSettingsRepo {
	return &fakeSettingsRepo{data: map[string]string{}}
}
func settingsKey(groupID int64, key string) string {
	return fmt.Sprintf("%d|%s", groupID, key)
}
func (r *fakeSettingsRepo) Get(_ context.Context, groupID int64, key string) (string, error) {
	return r.data[settingsKey(groupID, key)], nil
}
func (r *fakeSettingsRepo) Set(_ context.Context, groupID int64, key, value string) error {
	r.data[settingsKey(groupID, key)] = value
	return nil
}

type fakeNotifier struct {
	sent []string
}

func (n *fakeNotifier) Send(_ context.Context, tgID int64, text string) error {
	n.sent = append(n.sent, fmt.Sprintf("%d:%s", tgID, text))
	return nil
}

type fakeMessenger struct {
	published []QueueView
	edited    []QueueView
	deleted   []string
}

func (m *fakeMessenger) PublishQueue(_ context.Context, view QueueView) (int, error) {
	m.published = append(m.published, view)
	return 1000 + len(m.published), nil
}
func (m *fakeMessenger) EditQueue(_ context.Context, view QueueView) error {
	m.edited = append(m.edited, view)
	return nil
}
func (m *fakeMessenger) DeleteQueueMessage(_ context.Context, chatID int64, messageID int) error {
	m.deleted = append(m.deleted, fmt.Sprintf("%d:%d", chatID, messageID))
	return nil
}

type fakeCodes struct {
	n int
}

func (c *fakeCodes) NewCode() (string, error) {
	c.n++
	return fmt.Sprintf("CODE%d", c.n), nil
}

type testEnv struct {
	svc        *Service
	groups     *fakeGroupRepo
	students   *fakeStudentRepo
	invites    *fakeInviteRepo
	queues     *fakeQueueRepo
	entries    *fakeEntryRepo
	attendance *fakeAttendanceRepo
	settings   *fakeSettingsRepo
	notifier   *fakeNotifier
	messenger  *fakeMessenger
	clock      *fakeClock
	codes      *fakeCodes
}

func newTestEnv() *testEnv {
	e := &testEnv{
		groups:     newFakeGroupRepo(),
		students:   newFakeStudentRepo(),
		invites:    newFakeInviteRepo(),
		queues:     newFakeQueueRepo(),
		entries:    newFakeEntryRepo(),
		attendance: newFakeAttendanceRepo(),
		settings:   newFakeSettingsRepo(),
		notifier:   &fakeNotifier{},
		messenger:  &fakeMessenger{},
		clock:      &fakeClock{now: time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)},
		codes:      &fakeCodes{},
	}
	e.svc = New(Deps{
		Groups:     e.groups,
		Students:   e.students,
		Invites:    e.invites,
		Queues:     e.queues,
		Entries:    e.entries,
		Attendance: e.attendance,
		Settings:   e.settings,
		Notifier:   e.notifier,
		Messenger:  e.messenger,
		Clock:      e.clock,
		Codes:      e.codes,
		OwnerID:    42,
	})
	return e
}

func (e *testEnv) seedGroupWithTopic(t *testing.T) domain.Group {
	t.Helper()
	g, err := e.groups.Create(context.Background(), domain.Group{
		Title:   "ИС-21",
		ChatID:  -1001,
		TopicID: 55,
	})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func (e *testEnv) seedAdmin(t *testing.T, groupID int64) domain.Student {
	t.Helper()
	st, err := e.students.Create(context.Background(), domain.Student{
		GroupID:       groupID,
		TelegramID:    100,
		FullName:      "Староста",
		Role:          domain.RoleAdmin,
		RemindEnabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func (e *testEnv) seedStudent(t *testing.T, groupID int64, tgID int64, name string, trusted bool) domain.Student {
	t.Helper()
	st, err := e.students.Create(context.Background(), domain.Student{
		GroupID:       groupID,
		TelegramID:    tgID,
		FullName:      name,
		Role:          domain.RoleStudent,
		IsTrusted:     trusted,
		RemindEnabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func contains(s, sub string) bool { return strings.Contains(s, sub) }
