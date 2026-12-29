package application

import (
	"context"
	"time"

	"group-bot/internal/domain"
)

func (s *Service) SetRemind(ctx context.Context, tgID int64, enabled bool) error {
	st, err := s.studentByTelegram(ctx, tgID)
	if err != nil {
		return err
	}
	st.RemindEnabled = enabled
	return s.students.Update(ctx, st)
}

// SetIll включает/выключает больничный и проставляет/снимает статус ill на указанную дату.
func (s *Service) SetIll(ctx context.Context, tgID int64, ill bool, date string) error {
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return domain.ErrInvalidDate
	}
	st, err := s.studentByTelegram(ctx, tgID)
	if err != nil {
		return err
	}
	st.IsIll = ill
	if err := s.students.Update(ctx, st); err != nil {
		return err
	}
	if ill {
		_ = s.attendance.Set(ctx, domain.Attendance{
			StudentID:  st.ID,
			LessonDate: date,
			Status:     domain.StatusIll,
			MarkedBy:   domain.MarkedAuto,
			UpdatedAt:  s.now(),
		})
	} else {
		_ = s.attendance.ClearIll(ctx, st.ID, date)
	}
	s.refreshQueuesForDate(ctx, st.GroupID, date)
	return nil
}

func (s *Service) RenameStudent(ctx context.Context, studentID int64, fullName string) error {
	st, err := s.students.GetByID(ctx, studentID)
	if err != nil {
		return err
	}
	st.FullName = fullName
	return s.students.Update(ctx, st)
}
