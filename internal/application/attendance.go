package application

import (
	"context"
	"time"

	"group-bot/internal/domain"
)

func (s *Service) SetAttendance(ctx context.Context, tgID int64, date string, status domain.AttendanceStatus, pairs string) error {
	if !status.IsValid() {
		return domain.ErrInvalidStatus
	}
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return domain.ErrInvalidDate
	}
	st, err := s.studentByTelegram(ctx, tgID)
	if err != nil {
		return err
	}
	if status == domain.StatusPresent && pairs == "" {
		pairs = "all"
	}
	if err := s.attendance.Set(ctx, domain.Attendance{
		StudentID:     st.ID,
		LessonDate:    date,
		Status:        status,
		AttendedPairs: pairs,
		MarkedBy:      domain.MarkedSelf,
		UpdatedAt:     s.now(),
	}); err != nil {
		return err
	}
	s.refreshQueuesForDate(ctx, st.GroupID, date)
	return nil
}

func (s *Service) ResetAttendance(ctx context.Context, tgID int64, date string) error {
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return domain.ErrInvalidDate
	}
	st, err := s.studentByTelegram(ctx, tgID)
	if err != nil {
		return err
	}
	if err := s.attendance.Delete(ctx, st.ID, date); err != nil {
		return err
	}
	s.refreshQueuesForDate(ctx, st.GroupID, date)
	return nil
}

type AdminAttendanceInput struct {
	GroupID         int64
	ActorTG         int64
	TargetStudentID int64
	Date            string
	Status          domain.AttendanceStatus
	Pairs           string
}

func (s *Service) SetAttendanceByAdmin(ctx context.Context, in AdminAttendanceInput) error {
	if !in.Status.IsValid() {
		return domain.ErrInvalidStatus
	}
	if _, err := time.Parse("2006-01-02", in.Date); err != nil {
		return domain.ErrInvalidDate
	}
	actor, err := s.actor(ctx, in.GroupID, in.ActorTG)
	if err != nil {
		return err
	}
	if !actor.CanManage() {
		return domain.ErrUnauthorized
	}
	pairs := in.Pairs
	if in.Status == domain.StatusPresent && pairs == "" {
		pairs = "all"
	}
	if err := s.attendance.Set(ctx, domain.Attendance{
		StudentID:     in.TargetStudentID,
		LessonDate:    in.Date,
		Status:        in.Status,
		AttendedPairs: pairs,
		MarkedBy:      domain.MarkedAdmin,
		UpdatedAt:     s.now(),
	}); err != nil {
		return err
	}
	s.refreshQueuesForDate(ctx, in.GroupID, in.Date)
	return nil
}
