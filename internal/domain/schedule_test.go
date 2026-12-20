package domain

import "testing"

func TestPairTime(t *testing.T) {
	if got := PairTime(1); got != "09:00–10:30" {
		t.Fatalf("pair 1 = %q", got)
	}
	if got := PairTime(6); got != "18:00–19:30" {
		t.Fatalf("pair 6 = %q", got)
	}
	if got := PairTime(7); got != "" {
		t.Fatalf("pair 7 = %q, want empty", got)
	}
}

func TestIsValidPair(t *testing.T) {
	for i := 1; i <= 6; i++ {
		if !IsValidPair(i) {
			t.Errorf("pair %d must be valid", i)
		}
	}
	for _, i := range []int{0, -1, 7, 99} {
		if IsValidPair(i) {
			t.Errorf("pair %d must be invalid", i)
		}
	}
}

func TestFormatPairsList(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", "не выбрано"},
		{"1", "09:00–10:30"},
		{"1,3", "09:00–10:30, 12:40–14:10"},
		{"2", "10:40–12:10"},
		{"4,2", "10:40–12:10, 14:20–15:50"},
		{"7,99", "не выбрано"},
		{"1, 3", "09:00–10:30, 12:40–14:10"},
		{"1,2,3,4,5,6", "09:00–10:30, 10:40–12:10, 12:40–14:10, 14:20–15:50, 16:20–17:50, 18:00–19:30"},
	}
	for _, c := range cases {
		if got := FormatPairsList(c.in); got != c.want {
			t.Errorf("FormatPairsList(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
