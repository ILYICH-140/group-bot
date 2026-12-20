package application

import (
	"context"

	"group-bot/internal/domain"
)

type SummaryRow struct {
	Student       domain.Student
	Attendance    domain.Attendance
	HasAttendance bool
	Present       bool
}

func (s *Service) Summary(ctx context.Context, groupID, actorTG int64, date string) ([]SummaryRow, error) {
	if !s.IsOwner(actorTG) {
		actor, err := s.actor(ctx, groupID, actorTG)
		if err != nil {
			return nil, err
		}
		if !actor.CanManage() {
			return nil, domain.ErrUnauthorized
		}
	}
	students, err := s.students.ListByGroup(ctx, groupID)
	if err != nil {
		return nil, err
	}
	atts, err := s.attendance.ListByDate(ctx, groupID, date)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]domain.Attendance, len(atts))
	for _, a := range atts {
		byID[a.StudentID] = a
	}
	rows := make([]SummaryRow, 0, len(students))
	for _, st := range students {
		a, ok := byID[st.ID]
		present := false
		if st.IsIll {
			present = false
		} else if !ok {
			present = st.IsTrusted
		} else {
			switch a.Status {
			case domain.StatusPresent, domain.StatusPartial:
				present = true
			}
		}
		rows = append(rows, SummaryRow{
			Student: st, Attendance: a, HasAttendance: ok, Present: present,
		})
	}
	return rows, nil
}

func (s *Service) SetTrusted(ctx context.Context, groupID, actorTG, studentID int64, trusted bool) error {
	if !s.IsOwner(actorTG) {
		actor, err := s.actor(ctx, groupID, actorTG)
		if err != nil {
			return err
		}
		if !actor.CanManage() {
			return domain.ErrUnauthorized
		}
	}
	target, err := s.students.GetByID(ctx, studentID)
	if err != nil {
		return err
	}
	if target.GroupID != groupID {
		return domain.ErrStudentNotFound
	}
	target.IsTrusted = trusted
	return s.students.Update(ctx, target)
}
