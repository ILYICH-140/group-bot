package turso

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"group-bot/internal/domain"
)

func setupDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := Open(context.Background(), Config{LocalPath: ":memory:"})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestGroupAndStudentRepos(t *testing.T) {
	ctx := context.Background()
	db := setupDB(t)

	groups := NewGroupRepo(db)
	students := NewStudentRepo(db)

	g, err := groups.Create(ctx, domain.Group{Title: "ИС-21"})
	if err != nil {
		t.Fatal(err)
	}
	if g.ID == 0 {
		t.Fatal("expected id")
	}

	if err := groups.SetTopic(ctx, g.ID, -1001, 55); err != nil {
		t.Fatal(err)
	}
	g2, err := groups.Get(ctx, g.ID)
	if err != nil || g2.ChatID != -1001 || g2.TopicID != 55 {
		t.Fatalf("topic not set: %+v err=%v", g2, err)
	}

	s, err := students.Create(ctx, domain.Student{
		GroupID: g.ID, TelegramID: 100, FullName: "Староста",
		Role: domain.RoleAdmin, RemindEnabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if s.ID == 0 {
		t.Fatal("expected student id")
	}

	got, err := students.GetByTelegram(ctx, g.ID, 100)
	if err != nil || got.FullName != "Староста" || got.Role != domain.RoleAdmin || !got.RemindEnabled {
		t.Fatalf("GetByTelegram: %+v err=%v", got, err)
	}
	if _, err := students.GetByTelegram(ctx, g.ID, 999); !errors.Is(err, domain.ErrStudentNotFound) {
		t.Fatalf("missing student: %v", err)
	}

	_, _ = students.Create(ctx, domain.Student{
		GroupID: g.ID, TelegramID: 101, FullName: "Иванов Иван", Role: domain.RoleStudent, RemindEnabled: true,
	})
	_, _ = students.Create(ctx, domain.Student{
		GroupID: g.ID, TelegramID: 102, FullName: "Абрикосов", Role: domain.RoleStudent, RemindEnabled: true,
	})
	list, err := students.ListByGroup(ctx, g.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 {
		t.Fatalf("list len=%d", len(list))
	}
	if list[0].FullName != "Абрикосов" {
		t.Fatalf("expected alphabetical first, got %q", list[0].FullName)
	}

	g2Created, _ := groups.Create(ctx, domain.Group{Title: "ИС-22"})
	_, _ = students.Create(ctx, domain.Student{
		GroupID: g2Created.ID, TelegramID: 100, FullName: "Староста 2", Role: domain.RoleAdmin,
	})
	found, err := students.FindByTelegram(ctx, 100)
	if err != nil || len(found) != 2 {
		t.Fatalf("FindByTelegram: found=%d err=%v", len(found), err)
	}
}

func TestInviteRepoConsume(t *testing.T) {
	ctx := context.Background()
	db := setupDB(t)

	groups := NewGroupRepo(db)
	invites := NewInviteRepo(db)
	g, _ := groups.Create(ctx, domain.Group{Title: "G"})

	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	_, err := invites.Create(ctx, domain.Invite{
		Code: "ABC", GroupID: g.ID, Role: domain.RoleStudent,
		MaxUses: 2, ExpiresAt: now.Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}

	inv, err := invites.Consume(ctx, "ABC", now)
	if err != nil || inv.UsedCount != 1 {
		t.Fatalf("first consume: inv=%+v err=%v", inv, err)
	}
	inv, err = invites.Consume(ctx, "ABC", now)
	if err != nil || inv.UsedCount != 2 {
		t.Fatalf("second consume: inv=%+v err=%v", inv, err)
	}
	if _, err := invites.Consume(ctx, "ABC", now); !errors.Is(err, domain.ErrInviteExhausted) {
		t.Fatalf("third consume: got %v", err)
	}

	_, _ = invites.Create(ctx, domain.Invite{Code: "REV", GroupID: g.ID, Role: domain.RoleStudent, MaxUses: 1})
	_ = invites.Revoke(ctx, "REV")
	if _, err := invites.Consume(ctx, "REV", now); !errors.Is(err, domain.ErrInviteRevoked) {
		t.Fatalf("revoked: got %v", err)
	}

	if _, err := invites.Consume(ctx, "NOPE", now); !errors.Is(err, domain.ErrInviteNotFound) {
		t.Fatalf("missing: got %v", err)
	}
}

func TestQueueAndEntryRepos(t *testing.T) {
	ctx := context.Background()
	db := setupDB(t)

	groups := NewGroupRepo(db)
	students := NewStudentRepo(db)
	queues := NewQueueRepo(db)
	entries := NewEntryRepo(db)

	g, _ := groups.Create(ctx, domain.Group{Title: "G", ChatID: -1, TopicID: 5})
	s1, _ := students.Create(ctx, domain.Student{GroupID: g.ID, TelegramID: 1, FullName: "A", Role: domain.RoleStudent})
	s2, _ := students.Create(ctx, domain.Student{GroupID: g.ID, TelegramID: 2, FullName: "B", Role: domain.RoleStudent})

	q, err := queues.Create(ctx, domain.Queue{
		GroupID: g.ID, Title: "АиСД", LessonDate: "2026-12-19", PairNumber: 2,
		ChatID: g.ChatID, TopicID: g.TopicID, IsOpen: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := entries.Add(ctx, q.ID, s1.ID); err != nil {
		t.Fatalf("add s1: %v", err)
	}
	if _, err := entries.Add(ctx, q.ID, s2.ID); err != nil {
		t.Fatalf("add s2: %v", err)
	}
	if _, err := entries.Add(ctx, q.ID, s1.ID); !errors.Is(err, domain.ErrAlreadyInQueue) {
		t.Fatalf("duplicate add: %v", err)
	}

	pos, err := entries.Position(ctx, q.ID, s2.ID)
	if err != nil || pos != 2 {
		t.Fatalf("pos=%d err=%v", pos, err)
	}

	if err := entries.SkipWithNext(ctx, q.ID, s1.ID); err != nil {
		t.Fatalf("skip: %v", err)
	}
	list, _ := entries.List(ctx, q.ID)
	if list[0].StudentID != s2.ID || list[1].StudentID != s1.ID {
		t.Fatalf("after skip order: %+v", list)
	}
	if err := entries.SkipWithNext(ctx, q.ID, s1.ID); !errors.Is(err, domain.ErrLastInQueue) {
		t.Fatalf("skip last: %v", err)
	}

	removed, err := entries.Remove(ctx, q.ID, s2.ID)
	if err != nil || !removed {
		t.Fatalf("remove: %v %v", removed, err)
	}
	if removed, _ := entries.Remove(ctx, q.ID, s2.ID); removed {
		t.Fatal("second remove must be false")
	}

	q2, _ := queues.Create(ctx, domain.Queue{
		GroupID: g.ID, Title: "Closed", LessonDate: "2026-12-20", PairNumber: 1,
		ChatID: g.ChatID, TopicID: g.TopicID, IsOpen: false, OpenAt: "2026-12-19 20:00",
	})
	ready, _ := queues.ListReadyToOpen(ctx, "2026-12-19 19:59")
	if len(ready) != 0 {
		t.Fatalf("ready before: %+v", ready)
	}
	ready, _ = queues.ListReadyToOpen(ctx, "2026-12-19 20:00")
	if len(ready) != 1 || ready[0].ID != q2.ID {
		t.Fatalf("ready at: %+v", ready)
	}
	_ = queues.MarkOpened(ctx, q2.ID)
	q2f, _ := queues.Get(ctx, q2.ID)
	if !q2f.IsOpen || q2f.OpenAt != "" {
		t.Fatalf("after MarkOpened: %+v", q2f)
	}
}

func TestAttendanceRepoSetAndRange(t *testing.T) {
	ctx := context.Background()
	db := setupDB(t)

	groups := NewGroupRepo(db)
	students := NewStudentRepo(db)
	atts := NewAttendanceRepo(db)

	g, _ := groups.Create(ctx, domain.Group{Title: "G"})
	s1, _ := students.Create(ctx, domain.Student{GroupID: g.ID, TelegramID: 1, FullName: "A", Role: domain.RoleStudent})
	s2, _ := students.Create(ctx, domain.Student{GroupID: g.ID, TelegramID: 2, FullName: "B", Role: domain.RoleStudent})

	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	if err := atts.Set(ctx, domain.Attendance{
		StudentID: s1.ID, LessonDate: "2026-12-19",
		Status: domain.StatusPartial, AttendedPairs: "1,3",
		MarkedBy: domain.MarkedSelf, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := atts.Set(ctx, domain.Attendance{
		StudentID: s1.ID, LessonDate: "2026-12-19",
		Status: domain.StatusAbsent, AttendedPairs: "",
		MarkedBy: domain.MarkedAdmin, UpdatedAt: now.Add(time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	a, ok, err := atts.Get(ctx, s1.ID, "2026-12-19")
	if err != nil || !ok || a.Status != domain.StatusAbsent || a.MarkedBy != domain.MarkedAdmin {
		t.Fatalf("get: %+v ok=%v err=%v", a, ok, err)
	}

	if err := atts.Set(ctx, domain.Attendance{
		StudentID: s2.ID, LessonDate: "2026-12-20",
		Status: domain.StatusPresent, MarkedBy: domain.MarkedSelf, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	list, _ := atts.ListByDate(ctx, g.ID, "2026-12-19")
	if len(list) != 1 {
		t.Fatalf("ListByDate=%d", len(list))
	}
	rangeList, _ := atts.ListRangeByGroup(ctx, g.ID, "2026-12-19", "2026-12-20")
	if len(rangeList) != 2 {
		t.Fatalf("ListRangeByGroup=%d", len(rangeList))
	}
	n, err := atts.DeleteBefore(ctx, "2026-12-20")
	if err != nil || n != 1 {
		t.Fatalf("DeleteBefore=%d err=%v", n, err)
	}
}

func TestSettingsRepo(t *testing.T) {
	ctx := context.Background()
	db := setupDB(t)
	groups := NewGroupRepo(db)
	settings := NewSettingsRepo(db)
	g, _ := groups.Create(ctx, domain.Group{Title: "G"})

	if v, err := settings.Get(ctx, g.ID, "k"); err != nil || v != "" {
		t.Fatalf("missing: v=%q err=%v", v, err)
	}
	if err := settings.Set(ctx, g.ID, "k", "v1"); err != nil {
		t.Fatal(err)
	}
	if err := settings.Set(ctx, g.ID, "k", "v2"); err != nil {
		t.Fatal(err)
	}
	if v, _ := settings.Get(ctx, g.ID, "k"); v != "v2" {
		t.Fatalf("v=%q", v)
	}
}
