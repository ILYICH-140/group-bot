package application

import (
	"context"
	"errors"
	"testing"

	"group-bot/internal/domain"
)

func TestCreateQueueValidation(t *testing.T) {
	ctx := context.Background()
	env := newTestEnv()
	g := env.seedGroupWithTopic(t)
	env.seedAdmin(t, g.ID)
	env.seedStudent(t, g.ID, 200, "Иванов", false)

	_, err := env.svc.CreateQueue(ctx, CreateQueueInput{
		GroupID: g.ID, ActorTG: 200, Title: "АиСД", LessonDate: "2026-12-19", PairNumber: 1,
	})
	if !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("non-admin: got %v", err)
	}

	_, err = env.svc.CreateQueue(ctx, CreateQueueInput{
		GroupID: g.ID, ActorTG: 100, Title: "A", LessonDate: "2026-12-19", PairNumber: 1,
	})
	if !errors.Is(err, domain.ErrInvalidTitle) {
		t.Fatalf("short title: got %v", err)
	}

	_, err = env.svc.CreateQueue(ctx, CreateQueueInput{
		GroupID: g.ID, ActorTG: 100, Title: "АиСД", LessonDate: "2026-12-19", PairNumber: 7,
	})
	if !errors.Is(err, domain.ErrInvalidPairNum) {
		t.Fatalf("bad pair: got %v", err)
	}

	_, err = env.svc.CreateQueue(ctx, CreateQueueInput{
		GroupID: g.ID, ActorTG: 100, Title: "АиСД", LessonDate: "2026-13-40", PairNumber: 1,
	})
	if !errors.Is(err, domain.ErrInvalidDate) {
		t.Fatalf("bad date: got %v", err)
	}

	g2, _ := env.groups.Create(ctx, domain.Group{Title: "Без топика"})
	_, _ = env.students.Create(ctx, domain.Student{
		GroupID: g2.ID, TelegramID: 101, FullName: "Админ2", Role: domain.RoleAdmin,
	})
	_, err = env.svc.CreateQueue(ctx, CreateQueueInput{
		GroupID: g2.ID, ActorTG: 101, Title: "АиСД", LessonDate: "2026-12-19", PairNumber: 1,
	})
	if !errors.Is(err, domain.ErrTopicNotSet) {
		t.Fatalf("no topic: got %v", err)
	}
}

func TestQueueLifecycleAndPresence(t *testing.T) {
	ctx := context.Background()
	env := newTestEnv()
	g := env.seedGroupWithTopic(t)
	env.seedAdmin(t, g.ID)
	ivanov := env.seedStudent(t, g.ID, 200, "Иванов Иван", true)
	petrov := env.seedStudent(t, g.ID, 201, "Петров Пётр", false)

	q, err := env.svc.CreateQueue(ctx, CreateQueueInput{
		GroupID: g.ID, ActorTG: 100, Title: "АиСД защита", LessonDate: "2026-12-19", PairNumber: 2,
	})
	if err != nil {
		t.Fatalf("CreateQueue: %v", err)
	}
	if !q.IsOpen || q.MessageID == 0 || len(env.messenger.published) != 1 {
		t.Fatalf("queue not published: %+v published=%d", q, len(env.messenger.published))
	}

	pos1, err := env.svc.JoinQueue(ctx, q.ID, 200)
	if err != nil || pos1 != 1 {
		t.Fatalf("join 200: pos=%d err=%v", pos1, err)
	}
	pos2, err := env.svc.JoinQueue(ctx, q.ID, 201)
	if err != nil || pos2 != 2 {
		t.Fatalf("join 201: pos=%d err=%v", pos2, err)
	}
	if _, err := env.svc.JoinQueue(ctx, q.ID, 200); !errors.Is(err, domain.ErrAlreadyInQueue) {
		t.Fatalf("duplicate join: got %v", err)
	}

	// initial: Иванов trusted → present, Петров обычный без отметки → absent
	view, err := env.svc.buildQueueView(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Lines) != 2 || !view.Lines[0].IsPresent || view.Lines[1].IsPresent {
		t.Fatalf("initial presence wrong: %+v", view.Lines)
	}

	// Петров отмечает partial 1,3, пара = 2 → отсутствует (не «с 1 по 3»)
	_ = env.attendance.Set(ctx, domain.Attendance{
		StudentID: petrov.ID, LessonDate: "2026-12-19",
		Status: domain.StatusPartial, AttendedPairs: "1,3",
	})
	view, _ = env.svc.buildQueueView(ctx, q)
	if view.Lines[1].IsPresent {
		t.Fatalf("partial 1,3 must not count pair 2: %+v", view.Lines[1])
	}

	// Петров partial 2 → присутствует
	_ = env.attendance.Set(ctx, domain.Attendance{
		StudentID: petrov.ID, LessonDate: "2026-12-19",
		Status: domain.StatusPartial, AttendedPairs: "2",
	})
	view, _ = env.svc.buildQueueView(ctx, q)
	if !view.Lines[1].IsPresent {
		t.Fatalf("partial 2 must count pair 2: %+v", view.Lines[1])
	}

	// sanity: убедимся что ID именно те, что ожидаем
	if ivanov.ID == petrov.ID {
		t.Fatalf("test setup broken: ivanov.ID == petrov.ID")
	}

	// skip: Иванов меняется с Петровым
	if _, err := env.svc.SkipQueue(ctx, q.ID, 200); err != nil {
		t.Fatalf("SkipQueue: %v", err)
	}
	entries, _ := env.entries.List(ctx, q.ID)
	if entries[0].StudentID != petrov.ID || entries[1].StudentID != ivanov.ID {
		t.Fatalf("after skip order wrong: %+v", entries)
	}
	if _, err := env.svc.SkipQueue(ctx, q.ID, 200); !errors.Is(err, domain.ErrLastInQueue) {
		t.Fatalf("skip last: got %v", err)
	}

	// leave Петрова
	removed, err := env.svc.LeaveQueue(ctx, q.ID, 201)
	if err != nil || !removed {
		t.Fatalf("leave: removed=%v err=%v", removed, err)
	}
	if entries, _ := env.entries.List(ctx, q.ID); len(entries) != 1 || entries[0].StudentID != ivanov.ID {
		t.Fatalf("after leave entries: %+v", entries)
	}

	// toggle closed
	q2, err := env.svc.ToggleQueue(ctx, q.ID, 100)
	if err != nil || q2.IsOpen {
		t.Fatalf("toggle close: %+v err=%v", q2, err)
	}
	if _, err := env.svc.JoinQueue(ctx, q.ID, 201); !errors.Is(err, domain.ErrQueueClosed) {
		t.Fatalf("join closed: got %v", err)
	}

	// delete
	if err := env.svc.DeleteQueue(ctx, q.ID, 100); err != nil {
		t.Fatalf("DeleteQueue: %v", err)
	}
	if _, err := env.queues.Get(ctx, q.ID); !errors.Is(err, domain.ErrQueueNotFound) {
		t.Fatalf("queue not deleted: %v", err)
	}
	if len(env.messenger.deleted) != 1 {
		t.Fatalf("message not deleted: %+v", env.messenger.deleted)
	}
}
