package application

import (
	"context"
	"errors"
	"time"

	"group-bot/internal/domain"
)

type CreateInviteInput struct {
	GroupID         int64
	ActorTelegramID int64
	Role            domain.Role
	MaxUses         int
	TTL             time.Duration
}

func (s *Service) CreateInvite(ctx context.Context, in CreateInviteInput) (domain.Invite, error) {
	if in.Role != domain.RoleStudent && in.Role != domain.RoleAdmin {
		return domain.Invite{}, domain.ErrUnauthorized
	}
	isOwner := s.IsOwner(in.ActorTelegramID)
	if !isOwner {
		actor, err := s.actor(ctx, in.GroupID, in.ActorTelegramID)
		if err != nil {
			return domain.Invite{}, err
		}
		if !actor.CanManage() {
			return domain.Invite{}, domain.ErrUnauthorized
		}
		if in.Role == domain.RoleAdmin {
			return domain.Invite{}, domain.ErrUnauthorized
		}
	}
	if in.MaxUses <= 0 {
		in.MaxUses = 1
	}
	code, err := s.codes.NewCode()
	if err != nil {
		return domain.Invite{}, err
	}
	var expires time.Time
	if in.TTL != 0 {
		expires = s.now().Add(in.TTL)
	}
	return s.invites.Create(ctx, domain.Invite{
		Code:      code,
		GroupID:   in.GroupID,
		Role:      in.Role,
		MaxUses:   in.MaxUses,
		ExpiresAt: expires,
	})
}

func (s *Service) RevokeInvite(ctx context.Context, groupID, actorTG int64, code string) error {
	if !s.IsOwner(actorTG) {
		actor, err := s.actor(ctx, groupID, actorTG)
		if err != nil {
			return err
		}
		if !actor.CanManage() {
			return domain.ErrUnauthorized
		}
	}
	inv, err := s.invites.GetByCode(ctx, code)
	if err != nil {
		return err
	}
	if inv.GroupID != groupID {
		return domain.ErrInviteNotFound
	}
	return s.invites.Revoke(ctx, code)
}

func (s *Service) JoinByInvite(ctx context.Context, code string, tgID int64, fullName, username string) (domain.Student, error) {
	inv, err := s.invites.GetByCode(ctx, code)
	if err != nil {
		return domain.Student{}, err
	}
	if err := inv.IsUsable(s.now()); err != nil {
		return domain.Student{}, err
	}
	_, err = s.students.GetByTelegram(ctx, inv.GroupID, tgID)
	if err == nil {
		return domain.Student{}, domain.ErrAlreadyMember
	}
	if !errors.Is(err, domain.ErrStudentNotFound) {
		return domain.Student{}, err
	}
	consumed, err := s.invites.Consume(ctx, code, s.now())
	if err != nil {
		return domain.Student{}, err
	}
	if fullName == "" {
		fullName = "Студент"
	}
	return s.students.Create(ctx, domain.Student{
		GroupID:       consumed.GroupID,
		TelegramID:    tgID,
		Username:      username,
		FullName:      fullName,
		Role:          consumed.Role,
		RemindEnabled: true,
	})
}
