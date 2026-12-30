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

// SetRole меняет роль студента.
// Владелец может менять любую роль; admin (староста) — меняет только deputy/student в своей группе.
// При назначении admin старый admin группы становится student.
func (s *Service) SetRole(ctx context.Context, groupID, actorTG, studentID int64, role domain.Role) error {
	if !role.IsValid() {
		return domain.ErrUnauthorized
	}
	isOwner := s.IsOwner(actorTG)
	if !isOwner {
		actor, err := s.actor(ctx, groupID, actorTG)
		if err != nil {
			return err
		}
		if !actor.IsAdmin() {
			return domain.ErrUnauthorized
		}
		if role == domain.RoleAdmin {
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
	if target.Role == role {
		return nil
	}

	// Если назначаем admin — снять admin с текущего.
	if role == domain.RoleAdmin {
		students, err := s.students.ListByGroup(ctx, groupID)
		if err != nil {
			return err
		}
		for _, st := range students {
			if st.ID != target.ID && st.Role == domain.RoleAdmin {
				st.Role = domain.RoleStudent
				if err := s.students.Update(ctx, st); err != nil {
					return err
				}
			}
		}
	}

	oldRole := target.Role
	target.Role = role
	if err := s.students.Update(ctx, target); err != nil {
		return err
	}

	// Уведомления (через Notifier, если есть).
	if s.notifier != nil {
		_ = s.notifier.Send(ctx, target.TelegramID, roleNotifyText(role, oldRole))
	}
	return nil
}

func roleNotifyText(newRole, oldRole domain.Role) string {
	switch newRole {
	case domain.RoleAdmin:
		return "👑 Тебя назначили старостой группы."
	case domain.RoleDeputy:
		return "🛡️ Тебя назначили замом старосты."
	default:
		if oldRole == domain.RoleAdmin || oldRole == domain.RoleDeputy {
			return "👤 Ты больше не староста/зам — теперь обычный студент."
		}
		return "👤 Ты снова обычный студент."
	}
}

// RemoveStudent удаляет студента из группы (hard delete, каскадом уходят очередь и посещаемость).
// Владелец — любого, кроме себя; admin — в своей группе, кроме себя и admin.
func (s *Service) RemoveStudent(ctx context.Context, groupID, actorTG, studentID int64) error {
	isOwner := s.IsOwner(actorTG)
	if !isOwner {
		actor, err := s.actor(ctx, groupID, actorTG)
		if err != nil {
			return err
		}
		if !actor.IsAdmin() {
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
	if target.TelegramID == actorTG {
		return domain.ErrUnauthorized
	}
	if target.TelegramID == s.ownerID {
		return domain.ErrUnauthorized
	}
	if !isOwner && target.Role == domain.RoleAdmin {
		return domain.ErrUnauthorized
	}

	if err := s.students.Delete(ctx, studentID); err != nil {
		return err
	}
	if s.notifier != nil {
		title := ""
		if g, err := s.groups.Get(ctx, groupID); err == nil {
			title = g.Title
		}
		msg := "🚫 Тебя удалили из группы"
		if title != "" {
			msg += " «" + title + "»"
		}
		msg += ". Доступ к боту закрыт."
		_ = s.notifier.Send(ctx, target.TelegramID, msg)
	}
	return nil
}
