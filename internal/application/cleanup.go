package application

import (
	"context"
	"errors"
	"time"

	"group-bot/internal/domain"
)

type CleanupResult struct {
	Attendance int64
	Queues     int64
	Invites    int64
}

func (s *Service) Cleanup(ctx context.Context, retention time.Duration) (CleanupResult, error) {
	before := s.now().Add(-retention)
	date := before.In(domain.MSK()).Format("2006-01-02")

	attN, err1 := s.attendance.DeleteBefore(ctx, date)
	qN, err2 := s.queues.DeleteClosedBefore(ctx, before)
	invN, err3 := s.invites.DeleteStaleBefore(ctx, before)

	return CleanupResult{Attendance: attN, Queues: qN, Invites: invN}, errors.Join(err1, err2, err3)
}
