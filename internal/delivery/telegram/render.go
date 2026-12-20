package telegram

import (
	"fmt"
	"html"
	"strings"

	"group-bot/internal/application"
	"group-bot/internal/domain"
)

func renderQueue(v application.QueueView) string {
	q := v.Queue
	var b strings.Builder
	b.WriteString("<b>" + html.EscapeString(q.Title) + "</b>\n")
	b.WriteString("📅 " + domain.FormatDisplayDate(q.LessonDate) + " (" + domain.PairTime(q.PairNumber) + ")\n")

	if !q.IsOpen && q.OpenAt != "" {
		openTime := q.OpenAt
		if len(openTime) >= 16 {
			openTime = openTime[11:16]
		}
		b.WriteString("⏳ <b>Запись откроется автоматически в " + openTime + "!</b>\n")
		return b.String()
	}
	if q.IsOpen {
		b.WriteString("Статус: 🟢 Запись открыта\n\n")
	} else {
		b.WriteString("Статус: 🔒 Запись закрыта\n\n")
	}
	if len(v.Lines) == 0 {
		b.WriteString("<i>Список пока пуст.</i>")
		return b.String()
	}
	for _, ln := range v.Lines {
		b.WriteString(fmt.Sprintf("%d. <a href=\"tg://user?id=%d\">%s</a>",
			ln.Position, ln.TelegramID, html.EscapeString(ln.FullName)))
		if !ln.IsPresent {
			b.WriteString(" ⚠️ <i>[Нет на паре]</i>")
		}
		b.WriteString("\n")
	}
	return b.String()
}
