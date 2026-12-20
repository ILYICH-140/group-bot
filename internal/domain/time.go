package domain

import "time"

var mskLoc = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		return time.FixedZone("MSK", 3*3600)
	}
	return loc
}()

// MSK — фиксированная зона Москвы (на случай, если tzdata недоступна).
func MSK() *time.Location { return mskLoc }

// DateMSK — дата в формате БД (YYYY-MM-DD) по Москве.
func DateMSK(t time.Time) string {
	return t.In(mskLoc).Format("2006-01-02")
}

// TodayStartMSK — начало дня по Москве для t.
func TodayStartMSK(t time.Time) time.Time {
	n := t.In(mskLoc)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, mskLoc)
}

// FormatDisplayDate — "2026-12-13" → "13.12.2026".
func FormatDisplayDate(dbDate string) string {
	t, err := time.Parse("2006-01-02", dbDate)
	if err != nil {
		return dbDate
	}
	return t.Format("02.01.2006")
}

var weekdayNames = map[time.Weekday]string{
	time.Sunday:    "Вс",
	time.Monday:    "Пн",
	time.Tuesday:   "Вт",
	time.Wednesday: "Ср",
	time.Thursday:  "Чт",
	time.Friday:    "Пт",
	time.Saturday:  "Сб",
}

// FormatWeekday — "16.12.2026 (Ср)".
func FormatWeekday(t time.Time) string {
	return t.Format("02.01.2006") + " (" + weekdayNames[t.Weekday()] + ")"
}

// FormatElapsed — "5m", "1h 20m", "2d" между then и now.
func FormatElapsed(then, now time.Time) string {
	if then.IsZero() {
		return ""
	}
	d := now.Sub(then)
	if d < time.Minute {
		return "0m"
	}
	if d < time.Hour {
		return formatMinutes(int(d.Minutes()))
	}
	if d < 24*time.Hour {
		h := int(d.Hours())
		m := int(d.Minutes()) % 60
		if m == 0 {
			return formatHours(h)
		}
		return formatHoursMinutes(h, m)
	}
	return formatDays(int(d.Hours()) / 24)
}

func formatMinutes(m int) string         { return itoa(m) + "m" }
func formatHours(h int) string           { return itoa(h) + "h" }
func formatDays(d int) string            { return itoa(d) + "d" }
func formatHoursMinutes(h, m int) string { return itoa(h) + "h " + itoa(m) + "m" }

func itoa(n int) string {
	if n < 0 {
		n = -n
	}
	if n < 10 {
		return string(rune('0' + n))
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
