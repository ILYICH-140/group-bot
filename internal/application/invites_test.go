package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"group-bot/internal/domain"
)

func TestCreateInviteAndJoin(t *testing.T) {
	ctx := context.Background()
	env := newTestEnv()
	g := env.seedGroupWithTopic(t)
	env.seedAdmin(t, g.ID)

	inv, err := env.svc.CreateInvite(ctx, CreateInviteInput{
		GroupID:         g.ID,
		ActorTelegramID: 100,
		Role:            domain.RoleStudent,
		MaxUses:         1,
		TTL:             24 * time.Hour,
	})
	if err != nil {
		t.Fatalf("CreateInvite: %v", err)
	}
	if inv.Code != "CODE1" || inv.MaxUses != 1 || inv.ExpiresAt.IsZero() {
		t.Fatalf("unexpected invite: %+v", inv)
	}

	st, err := env.svc.JoinByInvite(ctx, inv.Code, 300, "Петров Пётр", "")
	if err != nil {
		t.Fatalf("JoinByInvite: %v", err)
	}
	if st.GroupID != g.ID || st.TelegramID != 300 || st.Role != domain.RoleStudent {
		t.Fatalf("unexpected student: %+v", st)
	}

	// повторное использование того же кода
	if _, err := env.svc.JoinByInvite(ctx, inv.Code, 301, "Сидоров", ""); !errors.Is(err, domain.ErrInviteExhausted) {
		t.Fatalf("second join: got %v want ErrInviteExhausted", err)
	}
}

func TestCreateInviteByStudentForbidden(t *testing.T) {
	ctx := context.Background()
	env := newTestEnv()
	g := env.seedGroupWithTopic(t)
	env.seedAdmin(t, g.ID)
	env.seedStudent(t, g.ID, 200, "Иванов", false)

	_, err := env.svc.CreateInvite(ctx, CreateInviteInput{
		GroupID:         g.ID,
		ActorTelegramID: 200,
		Role:            domain.RoleStudent,
		MaxUses:         1,
	})
	if !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("got %v want ErrUnauthorized", err)
	}
}

func TestJoinRevokedAndExpiredInvite(t *testing.T) {
	ctx := context.Background()
	env := newTestEnv()
	g := env.seedGroupWithTopic(t)
	env.seedAdmin(t, g.ID)

	inv, _ := env.svc.CreateInvite(ctx, CreateInviteInput{
		GroupID: g.ID, ActorTelegramID: 100, Role: domain.RoleStudent, MaxUses: 1,
	})
	if err := env.svc.RevokeInvite(ctx, g.ID, 100, inv.Code); err != nil {
		t.Fatalf("RevokeInvite: %v", err)
	}
	if _, err := env.svc.JoinByInvite(ctx, inv.Code, 300, "X", ""); !errors.Is(err, domain.ErrInviteRevoked) {
		t.Fatalf("revoked join: got %v", err)
	}

	// положим просроченный инвайт напрямую
	_, _ = env.invites.Create(ctx, domain.Invite{
		Code: "EXPIRED", GroupID: g.ID, Role: domain.RoleStudent,
		MaxUses: 1, ExpiresAt: env.clock.Now().Add(-time.Hour),
	})
	if _, err := env.svc.JoinByInvite(ctx, "EXPIRED", 301, "Y", ""); !errors.Is(err, domain.ErrInviteExpired) {
		t.Fatalf("expired join: got %v", err)
	}
}

func TestJoinAlreadyMember(t *testing.T) {
	ctx := context.Background()
	env := newTestEnv()
	g := env.seedGroupWithTopic(t)
	env.seedAdmin(t, g.ID)
	env.seedStudent(t, g.ID, 200, "Иванов", false)

	inv, _ := env.svc.CreateInvite(ctx, CreateInviteInput{
		GroupID: g.ID, ActorTelegramID: 100, Role: domain.RoleStudent, MaxUses: 5,
	})
	if _, err := env.svc.JoinByInvite(ctx, inv.Code, 200, "Иванов", ""); !errors.Is(err, domain.ErrAlreadyMember) {
		t.Fatalf("got %v want ErrAlreadyMember", err)
	}
}

func TestAdminInviteCreatesAdmin(t *testing.T) {
	ctx := context.Background()
	env := newTestEnv()
	g := env.seedGroupWithTopic(t)
	env.seedAdmin(t, g.ID)

	inv, err := env.svc.CreateInvite(ctx, CreateInviteInput{
		GroupID: g.ID, ActorTelegramID: 42, Role: domain.RoleAdmin, MaxUses: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	st, err := env.svc.JoinByInvite(ctx, inv.Code, 500, "Новый Староста", "")
	if err != nil {
		t.Fatal(err)
	}
	if st.Role != domain.RoleAdmin {
		t.Fatalf("role = %q want admin", st.Role)
	}
}
