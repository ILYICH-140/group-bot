package database

import (
	"testing"

	"group-bot/internal/models"
)

// checkStudentPresence — сердце синхронизации очередей и посещаемости,
// поэтому покрываем тестами все варианты статусов.
func TestCheckStudentPresence(t *testing.T) {
	cases := []struct {
		name      string
		isTrusted bool
		att       *models.Attendance
		pairNum   int
		want      bool
	}{
		{"нет отметки + надёжный", true, nil, 3, true},
		{"нет отметки + обычный", false, nil, 3, false},
		{"present", false, &models.Attendance{Status: "present"}, 5, true},
		{"absent", false, &models.Attendance{Status: "absent"}, 5, false},
		{"ill", false, &models.Attendance{Status: "ill"}, 5, false},
		{"partial: пара совпадает", false, &models.Attendance{Status: "partial", AttendedPairs: "2,4"}, 4, true},
		{"partial: пара не совпадает", false, &models.Attendance{Status: "partial", AttendedPairs: "2,4"}, 3, false},
		{"partial с пробелами", false, &models.Attendance{Status: "partial", AttendedPairs: "2, 4"}, 4, true},
		{"неизвестный статус", false, &models.Attendance{Status: "unknown"}, 1, false},
	}
	for _, c := range cases {
		if got := checkStudentPresence(c.isTrusted, c.att, c.pairNum); got != c.want {
			t.Errorf("%s: checkStudentPresence = %v, хочу %v", c.name, got, c.want)
		}
	}
}
