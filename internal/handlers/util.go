package handlers

import (
	"strings"
	"time"
)

// mskLoc — часовой пояс Europe/Moscow с безопасным fallback на фиксированный UTC+3,
// чтобы даты бота не «езжали» на серверах с другой таймзоной (например, UTC на Render).
var mskLoc = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		return time.FixedZone("MSK", 3*3600)
	}
	return loc
}()

// nowMSK — единая точка правды для «сейчас»: все даты бота считаются по Москве.
func nowMSK() time.Time {
	return time.Now().In(mskLoc)
}

// todayMSK — сегодняшняя дата в формате БД (YYYY-MM-DD) по Москве.
func todayMSK() string {
	return nowMSK().Format("2006-01-02")
}

// mdEscaper экранирует спецсимволы legacy-Markdown Telegram (* _ ` [ и \),
// чтобы имена студентов с такими символами не ломали разметку сообщений.
var mdEscaper = strings.NewReplacer(
	`\`, `\\`,
	"*", `\*`,
	"_", `\_`,
	"`", "\\`",
	"[", `\[`,
)

// escapeMD делает имя/название безопасными для вставки в Markdown-текст.
func escapeMD(s string) string {
	return mdEscaper.Replace(s)
}

// weekdayNames — короткие русские названия дней недели (time.Format умеет только английские).
var weekdayNames = map[time.Weekday]string{
	time.Sunday:    "Вс",
	time.Monday:    "Пн",
	time.Tuesday:   "Вт",
	time.Wednesday: "Ср",
	time.Thursday:  "Чт",
	time.Friday:    "Пт",
	time.Saturday:  "Сб",
}

// formatWeekday возвращает дату вида "16.12.2026 (Ср)".
func formatWeekday(t time.Time) string {
	return t.Format("02.01.2006") + " (" + weekdayNames[t.Weekday()] + ")"
}
