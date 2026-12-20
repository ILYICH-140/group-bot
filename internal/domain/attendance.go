package domain

import (
	"strconv"
	"strings"
	"time"
)

type AttendanceStatus string

const (
	StatusPresent AttendanceStatus = "present"
	StatusPartial AttendanceStatus = "partial"
	StatusAbsent  AttendanceStatus = "absent"
	StatusIll     AttendanceStatus = "ill"
)

func (s AttendanceStatus) IsValid() bool {
	switch s {
	case StatusPresent, StatusPartial, StatusAbsent, StatusIll:
		return true
	}
	return false
}

type MarkedBy string

const (
	MarkedSelf  MarkedBy = "self"
	MarkedAdmin MarkedBy = "admin"
	MarkedAuto  MarkedBy = "auto"
	MarkedPulse MarkedBy = "pulse"
)

type Attendance struct {
	ID            int64
	StudentID     int64
	LessonDate    string
	Status        AttendanceStatus
	AttendedPairs string // "all", "" или "1,3,5"
	MarkedBy      MarkedBy
	UpdatedAt     time.Time
}

// IsPresentAt — был ли студент на паре pairNum согласно этой отметке.
func (a Attendance) IsPresentAt(pairNum int) bool {
	switch a.Status {
	case StatusPresent:
		return true
	case StatusAbsent, StatusIll:
		return false
	case StatusPartial:
		want := strconv.Itoa(pairNum)
		for _, p := range strings.Split(a.AttendedPairs, ",") {
			if strings.TrimSpace(p) == want {
				return true
			}
		}
		return false
	}
	return false
}

// StudentIsPresent — был ли студент на паре с учётом статуса доверия/больничного.
// att может быть nil (нет отметки на эту дату).
func StudentIsPresent(s Student, att *Attendance, pairNum int) bool {
	if s.IsIll {
		return false
	}
	if att == nil {
		return s.IsTrusted
	}
	return att.IsPresentAt(pairNum)
}
