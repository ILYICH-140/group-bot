package domain

import "testing"

func TestAttendanceStatusIsValid(t *testing.T) {
	valid := []AttendanceStatus{StatusPresent, StatusPartial, StatusAbsent, StatusIll}
	for _, s := range valid {
		if !s.IsValid() {
			t.Errorf("%q must be valid", s)
		}
	}
	if AttendanceStatus("").IsValid() || AttendanceStatus("weird").IsValid() {
		t.Fatal("invalid statuses must be rejected")
	}
}

func TestAttendanceIsPresentAt(t *testing.T) {
	cases := []struct {
		name string
		a    Attendance
		pair int
		want bool
	}{
		{"present any pair", Attendance{Status: StatusPresent}, 3, true},
		{"absent", Attendance{Status: StatusAbsent}, 1, false},
		{"ill", Attendance{Status: StatusIll}, 1, false},
		{"partial hits", Attendance{Status: StatusPartial, AttendedPairs: "1,3"}, 3, true},
		{"partial misses", Attendance{Status: StatusPartial, AttendedPairs: "1,3"}, 2, false},
		{"partial with spaces", Attendance{Status: StatusPartial, AttendedPairs: "1, 3"}, 3, true},
		{"partial empty pairs", Attendance{Status: StatusPartial, AttendedPairs: ""}, 1, false},
		{"unknown status", Attendance{Status: "weird"}, 1, false},
	}
	for _, c := range cases {
		if got := c.a.IsPresentAt(c.pair); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestStudentIsPresent(t *testing.T) {
	trusted := Student{IsTrusted: true}
	regular := Student{IsTrusted: false}
	ill := Student{IsTrusted: true, IsIll: true}

	pres := &Attendance{Status: StatusPresent}
	abs := &Attendance{Status: StatusAbsent}
	part := &Attendance{Status: StatusPartial, AttendedPairs: "2"}

	cases := []struct {
		name string
		s    Student
		att  *Attendance
		pair int
		want bool
	}{
		{"trusted no record", trusted, nil, 1, true},
		{"regular no record", regular, nil, 1, false},
		{"ill trusted no record", ill, nil, 1, false},
		{"trusted with present", trusted, pres, 1, true},
		{"trusted with absent", trusted, abs, 1, false},
		{"regular with present", regular, pres, 1, true},
		{"regular with partial hit", regular, part, 2, true},
		{"regular with partial miss", regular, part, 1, false},
		{"ill overrides present record", ill, pres, 1, false},
	}
	for _, c := range cases {
		if got := StudentIsPresent(c.s, c.att, c.pair); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}
