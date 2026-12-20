package application

import (
	"context"
	"strings"

	"group-bot/internal/domain"
)

func (s *Service) CreateGroup(ctx context.Context, title string) (domain.Group, error) {
	title = strings.TrimSpace(title)
	if len([]rune(title)) < 2 {
		return domain.Group{}, domain.ErrInvalidTitle
	}
	return s.groups.Create(ctx, domain.Group{Title: title})
}

func (s *Service) ListGroups(ctx context.Context) ([]domain.Group, error) {
	return s.groups.List(ctx)
}

func (s *Service) SetGroupTopic(ctx context.Context, groupID, actorTG, chatID int64, topicID int) error {
	if !s.IsOwner(actorTG) {
		actor, err := s.actor(ctx, groupID, actorTG)
		if err != nil {
			return err
		}
		if !actor.CanManage() {
			return domain.ErrUnauthorized
		}
	}
	if chatID == 0 || topicID == 0 {
		return domain.ErrTopicNotSet
	}
	return s.groups.SetTopic(ctx, groupID, chatID, topicID)
}

func (s *Service) DeleteGroup(ctx context.Context, groupID int64) error {
	return s.groups.Delete(ctx, groupID)
}
