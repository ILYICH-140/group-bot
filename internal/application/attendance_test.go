package application

import (
	"context"
	"errors"
	"testing"

	"group-bot/internal/domain"
)

func TestSetAttendanceSelf(t *testing.T) {
	ctx := context.Background()
	env := newTestEnv()
	g := env.seedGroupWithTopic(t)
	env.seedAdmin(t, g.ID)
	env.seedStudent(t, g.ID, 200, "Иванов", false)

	if err := env.svc.SetAttendance(ctx, 200, "2026-12-19", domain.StatusPartial, "1,3"); err != nil {
		t.Fatalf("SetAttendance: %v", err)
	}
	att, ok, _ := env.attendance.Get(ctx, 2, "2026-12-19")
	if !ok || att.Status != domain.StatusPartial || att.AttendedPairs != "1,3" || att.MarkedBy != domain.MarkedSelf {
		t.Fatalf("attendance=%+v ok=%v", att, ok)
	}

	// present без пар => "all"
	if err := env.svc.SetAttendance(ctx, 200, "2026-12-20", domain.StatusPresent, ""); err != nil {
		t.Fatal(err)
	}
	att, _, _ = env.attendance.Get(ctx, 2, "2026-12-20")
	if att.AttendedPairs != "all" {
		t.Fatalf("pairs=%q want all", att.AttendedPairs)
	}

	if err := env.svc.SetAttendance(ctx, 200, "2026-12-19", domain.AttendanceStatus("bad"), ""); !errors.Is(err, domain.ErrInvalidStatus) {
		t.Fatalf("invalid status: %v", err)
	}
	if err := env.svc.SetAttendance(ctx, 200, "bad-date", domain.StatusPresent, ""); !errors.Is(err, domain.ErrInvalidDate) {
		t.Fatalf("invalid date: %v", err)
	}
	if err := env.svc.SetAttendance(ctx, 999, "2026-12-19", domain.StatusPresent, ""); !errors.Is(err, domain.ErrStudentNotFound) {
		t.Fatalf("unknown student: %v", err)
	}
}

func TestSetAttendanceMultipleMemberships(t *testing.T) {
	ctx := context.Background()
	env := newTestEnv()
	g1 := env.seedGroupWithTopic(t)
	g2, _ := env.groups.Create(ctx, domain.Group{Title: "Другая"})
	env.seedStudent(t, g1.ID, 200, "Иванов", false)
	_, _ = env.students.Create(ctx, domain.Student{
		GroupID: g2.ID, TelegramID: 200, FullName: "Иванов", Role: domain.RoleStudent,
	})
	if err := env.svc.SetAttendance(ctx, 200, "2026-12-19", domain.StatusPresent, ""); !errors.Is(err, domain.ErrMultipleMemberships) {
		t.Fatalf("got %v want ErrMultipleMemberships", err)
	}
}

func TestSetAttendanceByAdmin(t *testing.T) {
	ctx := context.Background()
	env := newTestEnv()
	g := env.seedGroupWithTopic(t)
	env.seedAdmin(t, g.ID)
	st := env.seedStudent(t, g.ID, 200, "Иванов", true)

	if err := env.svc.SetAttendanceByAdmin(ctx, AdminAttendanceInput{
		GroupID: g.ID, ActorTG: 100, TargetStudentID: st.ID,
		Date: "2026-12-19", Status: domain.StatusAbsent,
	}); err != nil {
		t.Fatalf("admin set: %v", err)
	}
	att, ok, _ := env.attendance.Get(ctx, st.ID, "2026-12-19")
	if !ok || att.Status != domain.StatusAbsent || att.MarkedBy != domain.MarkedAdmin {
		t.Fatalf("attendance=%+v ok=%v", att, ok)
	}

	// не админ
	if err := env.svc.SetAttendanceByAdmin(ctx, AdminAttendanceInput{
		GroupID: g.ID, ActorTG: 200, TargetStudentID: st.ID,
		Date: "2026-12-19", Status: domain.StatusPresent,
	}); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("non-admin: got %v", err)
	}
}
