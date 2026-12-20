package application

import (
	"context"
	"errors"
	"time"

	"group-bot/internal/domain"
)

func (s *Service) RunScheduled(ctx context.Context, now time.Time) error {
	var errs []error
	if err := s.OpenReadyQueues(ctx, now); err != nil {
		errs = append(errs, err)
	}
	if err := s.RunDailyIll(ctx, now); err != nil {
		errs = append(errs, err)
	}
	if err := s.RunMorningNotify(ctx, now); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func (s *Service) RunDailyIll(ctx context.Context, now time.Time) error {
	nowMSK := now.In(domain.MSK())
	if nowMSK.Hour() == 0 && nowMSK.Minute() < 5 {
		return nil
	}
	today := nowMSK.Format("2006-01-02")
	groups, err := s.groups.List(ctx)
	if err != nil {
		return err
	}
	for _, g := range groups {
		if last, _ := s.settings.Get(ctx, g.ID, settingLastDailyIll); last == today {
			continue
		}
		students, err := s.students.ListByGroup(ctx, g.ID)
		if err != nil {
			continue
		}
		changed := false
		for _, st := range students {
			if !st.IsIll {
				continue
			}
			_ = s.attendance.Set(ctx, domain.Attendance{
				StudentID:  st.ID,
				LessonDate: today,
				Status:     domain.StatusIll,
				MarkedBy:   domain.MarkedAuto,
				UpdatedAt:  now,
			})
			changed = true
		}
		if changed {
			s.refreshQueuesForDate(ctx, g.ID, today)
		}
		_ = s.settings.Set(ctx, g.ID, settingLastDailyIll, today)
	}
	return nil
}
