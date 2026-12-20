package domain

import (
	"testing"
	"time"
)

func TestDateMSK(t *testing.T) {
	// 23:30 UTC 19 декабря = 02:30 МСК 20 декабря
	utc := time.Date(2026, 12, 19, 23, 30, 0, 0, time.UTC)
	if got := DateMSK(utc); got != "2026-12-20" {
		t.Fatalf("got %q, want 2026-12-20", got)
	}
}

func TestTodayStartMSK(t *testing.T) {
	utc := time.Date(2026, 12, 19, 23, 30, 0, 0, time.UTC)
	start := TodayStartMSK(utc)
	if start.Hour() != 0 || start.Minute() != 0 || start.Second() != 0 {
		t.Fatalf("not midnight: %v", start)
	}
	if got := start.Format("2006-01-02"); got != "2026-12-20" {
		t.Fatalf("date = %q", got)
	}
}

func TestFormatDisplayDate(t *testing.T) {
	if got := FormatDisplayDate("2026-12-13"); got != "13.12.2026" {
		t.Fatalf("got %q", got)
	}
	if got := FormatDisplayDate("bad"); got != "bad" {
		t.Fatalf("bad date = %q", got)
	}
}

func TestFormatWeekday(t *testing.T) {
	d := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	if got := FormatWeekday(d); got != "16.12.2026 (Ср)" {
		t.Fatalf("got %q", got)
	}
}

func TestFormatElapsed(t *testing.T) {
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		delta time.Duration
		want  string
	}{
		{0, "0m"},
		{30 * time.Second, "0m"},
		{5 * time.Minute, "5m"},
		{90 * time.Minute, "1h 30m"},
		{2 * time.Hour, "2h"},
		{25 * time.Hour, "1d"},
		{72 * time.Hour, "3d"},
	}
	for _, c := range cases {
		then := now.Add(-c.delta)
		if got := FormatElapsed(then, now); got != c.want {
			t.Errorf("delta %v: got %q want %q", c.delta, got, c.want)
		}
	}
	if got := FormatElapsed(time.Time{}, now); got != "" {
		t.Fatalf("zero time: %q", got)
	}
}
