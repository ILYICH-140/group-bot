package handlers

import (
	"sort"
	"strings"
	"time"
)

var mskLoc = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		return time.FixedZone("MSK", 3*3600)
	}
	return loc
}()

func nowMSK() time.Time {
	return time.Now().In(mskLoc)
}

func todayMSK() string {
	return nowMSK().Format("2006-01-02")
}

var mdEscaper = strings.NewReplacer(
	`\`, `\\`,
	"*", `\*`,
	"_", `\_`,
	"`", "\\`",
	"[", `\[`,
)

func escapeMD(s string) string {
	return mdEscaper.Replace(s)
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

func formatWeekday(t time.Time) string {
	return t.Format("02.01.2006") + " (" + weekdayNames[t.Weekday()] + ")"
}

// formatPairsList превращает "1,3" в "09:00–10:30, 12:40–14:10" (точные пары, без диапазона).
func formatPairsList(pairsStr string) string {
	if pairsStr == "" {
		return "не выбрано"
	}
	parts := strings.Split(pairsStr, ",")
	var valid []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if _, ok := pairTimes[p]; ok {
			valid = append(valid, p)
		}
	}
	if len(valid) == 0 {
		return "не выбрано"
	}
	sort.Strings(valid)
	out := make([]string, 0, len(valid))
	for _, p := range valid {
		out = append(out, pairTimes[p])
	}
	return strings.Join(out, ", ")
}
