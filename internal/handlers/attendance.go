package handlers

import (
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"group-bot/internal/database"

	tele "gopkg.in/telebot.v3"
)

// Стандартное расписание звонков МИРЭА
var pairTimes = map[string]string{
	"1": "09:00–10:30",
	"2": "10:40–12:10",
	"3": "12:40–14:10",
	"4": "14:20–15:50",
	"5": "16:20–17:50",
	"6": "18:00–19:30",
}

// formatPairs превращает строку "1,3" в единый диапазон времени от начала первой до конца последней пары ("09:00–14:10")
func formatPairs(pairsStr string) string {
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

	firstRange := pairTimes[valid[0]]
	lastRange := pairTimes[valid[len(valid)-1]]

	startParts := strings.Split(firstRange, "–")
	endParts := strings.Split(lastRange, "–")
	if len(startParts) == 2 && len(endParts) == 2 {
		return startParts[0] + "–" + endParts[1]
	}
	return firstRange
}

// formatDisplayDate превращает "2026-12-13" в формат "13.12.2026"
func formatDisplayDate(dbDate string) string {
	t, err := time.Parse("2006-01-02", dbDate)
	if err != nil {
		return dbDate
	}
	return t.Format("02.01.2006")
}

// formatElapsed форматирует прошедшее время с RFC3339 таймстампа ("15m", "1h 20m", "2d")
func formatElapsed(isoTime string) string {
	if isoTime == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, isoTime)
	if err != nil {
		return ""
	}
	d := time.Since(t)
	if d < time.Minute {
		return "0m"
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		h := int(d.Hours())
		m := int(d.Minutes()) % 60
		if m == 0 {
			return fmt.Sprintf("%dh", h)
		}
		return fmt.Sprintf("%dh %dm", h, m)
	}
	return fmt.Sprintf("%dd", int(d.Hours())/24)
}

// HandleAttendanceMenu открывается при нажатии на кнопку "📅 Моя посещаемость"
func (h *BotHandler) HandleAttendanceMenu(c tele.Context) error {
	today := time.Now().Format("2006-01-02")
	return h.renderAttendanceCard(c, today, false)
}

// renderAttendanceCard строит текст и inline-клавиатуру строго на сегодняшний день
func (h *BotHandler) renderAttendanceCard(c tele.Context, date string, isEdit bool) error {
	student, err := h.GetCachedStudent(c.Sender().ID)
	if err != nil || student == nil {
		return c.Send("Сначала зарегистрируйся через /start")
	}

	att, _ := database.GetAttendance(h.DB, student.ID, date)

	statusText := "⏳ Ещё не отмечено"
	if student.IsTrusted && att == nil {
		statusText = "✅ Весь день"
	} else if att != nil {
		switch att.Status {
		case "present":
			statusText = "✅ Присутствую (весь день)"
		case "partial":
			statusText = fmt.Sprintf("🌗 Частично (буду: %s)", formatPairs(att.AttendedPairs))
		case "absent":
			statusText = "❌ Отсутствую"
		case "ill":
			statusText = "🤒 Больничный"
		}
	}

	menu := &tele.ReplyMarkup{}

	btnPresent := menu.Data("✅ Весь день", "att_set", date+"|present")
	btnPartial := menu.Data("🌗 Частично (выбрать время)", "att_part_open", date+"|")
	btnAbsent := menu.Data("❌ Отсутствую", "att_set", date+"|absent")
	btnIll := menu.Data("🤒 Больничный", "att_set", date+"|ill")
	btnOtherDate := menu.Data("🗓 Отметиться на другой день", "att_pick_day", "")

	var rows []tele.Row
	rows = append(rows,
		menu.Row(btnPresent),
		menu.Row(btnPartial),
		menu.Row(btnAbsent, btnIll),
	)
	if att != nil && !student.IsIll {
		rows = append(rows, menu.Row(menu.Data("🔄 Сбросить отметку", "att_reset", date)))
	}
	rows = append(rows,
		menu.Row(btnOtherDate),
		menu.Row(menu.Data("⬅️ В главное меню", "nav_main")),
	)
	menu.Inline(rows...)

	dateHeader := fmt.Sprintf("📅 **Посещаемость на %s**", date)
	if date == time.Now().Format("2006-01-02") {
		dateHeader = fmt.Sprintf("📅 **Посещаемость на сегодня (%s)**", date)
	}

	text := fmt.Sprintf("%s\nСтудент: **%s**\nТекущий статус: **%s**\n\nВыбери свой статус на этот день:", dateHeader, student.FullName, statusText)

	if isEdit {
		return h.sendOrEdit(c, text, menu, tele.ModeMarkdown)
	}
	return h.sendOrEdit(c, text, menu, tele.ModeMarkdown)
}

// HandleAttendanceCallback обрабатывает нажатия на inline-кнопки посещаемости
func (h *BotHandler) HandleAttendanceCallback(c tele.Context) error {
	unique := strings.TrimSpace(c.Callback().Unique)
	data := strings.TrimSpace(c.Callback().Data)

	student, err := h.GetCachedStudent(c.Sender().ID)
	if err != nil || student == nil {
		return c.Respond(&tele.CallbackResponse{Text: "Ошибка профиля"})
	}

	switch unique {
	case "att_back":
		_ = c.Respond()
		return h.renderAttendanceCard(c, data, true)

	case "att_set":
		parts := strings.Split(data, "|")
		if len(parts) != 2 {
			return c.Respond()
		}
		date, status := parts[0], parts[1]
		pairs := ""
		if status == "present" {
			pairs = "all"
		}
		if err := database.SetAttendance(h.DB, student.ID, date, status, pairs, "self"); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "Ошибка сохранения"})
		}
		log.Printf("[ATTENDANCE] %s -> %s (%s)", student.FullName, status, date) // <-- ДОБАВИТЬ

		h.RefreshQueuesForDate(c.Bot(), date)
		_ = c.Respond(&tele.CallbackResponse{Text: "Статус сохранён!"})
		return h.renderAttendanceCard(c, date, true)

	case "att_part_open", "att_part_toggle":
		parts := strings.Split(data, "|")
		date := parts[0]
		selectedStr := ""
		if len(parts) > 1 {
			selectedStr = parts[1]
		}

		selected := make(map[string]bool)
		if selectedStr != "" {
			for _, p := range strings.Split(selectedStr, ",") {
				if p != "" {
					selected[p] = true
				}
			}
		}

		if unique == "att_part_toggle" && len(parts) == 3 {
			toggled := parts[2]
			if selected[toggled] {
				delete(selected, toggled)
			} else {
				selected[toggled] = true
			}
		}

		var sortedPairs []string
		for k := range selected {
			sortedPairs = append(sortedPairs, k)
		}
		sort.Strings(sortedPairs)
		newSelectedStr := strings.Join(sortedPairs, ",")

		menu := &tele.ReplyMarkup{}
		var rows []tele.Row

		for i := 1; i <= 6; i += 2 {
			num1 := fmt.Sprintf("%d", i)
			label1 := pairTimes[num1]
			if selected[num1] {
				label1 = "✅ " + label1
			}
			btn1 := menu.Data(label1, "att_part_toggle", fmt.Sprintf("%s|%s|%s", date, newSelectedStr, num1))

			num2 := fmt.Sprintf("%d", i+1)
			label2 := pairTimes[num2]
			if selected[num2] {
				label2 = "✅ " + label2
			}
			btn2 := menu.Data(label2, "att_part_toggle", fmt.Sprintf("%s|%s|%s", date, newSelectedStr, num2))

			rows = append(rows, menu.Row(btn1, btn2))
		}

		btnSave := menu.Data("💾 Сохранить время", "att_part_save", fmt.Sprintf("%s|%s", date, newSelectedStr))
		btnBack := menu.Data("⬅️ Назад", "att_back", date)
		rows = append(rows, menu.Row(btnSave), menu.Row(btnBack))

		menu.Inline(rows...)

		_ = c.Respond()
		text := fmt.Sprintf("🌗 **Частичное присутствие (%s)**\nОтметь интервалы времени, когда ты **будешь** на занятиях, и нажми «Сохранить»:", formatDisplayDate(date))
		return h.sendOrEdit(c, text, menu, tele.ModeMarkdown)

	case "att_pick_day":
		_ = c.Respond()
		now := time.Now()
		menu := &tele.ReplyMarkup{}
		var rows []tele.Row
		for i := 0; i < 7; i++ {
			d := now.AddDate(0, 0, i)
			label := d.Format("02.01.2006 (Mon)")
			if i == 0 {
				label = "Сегодня — " + d.Format("02.01")
			}
			rows = append(rows, menu.Row(menu.Data(label, "att_back", d.Format("2006-01-02"))))
		}
		menu.Inline(rows...)
		return h.sendOrEdit(c, "🗓 **Выбери дату**, на которую хочешь отметить посещаемость:", menu, tele.ModeMarkdown)

	case "att_part_save":
		parts := strings.Split(data, "|")
		date := parts[0]
		pairs := ""
		if len(parts) > 1 {
			pairs = parts[1]
		}
		if pairs == "" {
			return c.Respond(&tele.CallbackResponse{Text: "Выбери хотя бы один интервал!", ShowAlert: true})
		}
		if err := database.SetAttendance(h.DB, student.ID, date, "partial", pairs, "self"); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "Ошибка сохранения"})
		}
		log.Printf("[ATTENDANCE] %s -> partial [%s] (%s)", student.FullName, pairs, date) // <-- ДОБАВИТЬ

		h.RefreshQueuesForDate(c.Bot(), date)
		_ = c.Respond(&tele.CallbackResponse{Text: "Время сохранено!"})
		return h.renderAttendanceCard(c, date, true)

	case "att_reset":
		if err := database.DeleteAttendance(h.DB, student.ID, data); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "Ошибка сброса отметки"})
		}
		log.Printf("[ATTENDANCE] %s -> сбросил отметку (%s)", student.FullName, data) // <-- ДОБАВИТЬ

		h.RefreshQueuesForDate(c.Bot(), data)
		_ = c.Respond(&tele.CallbackResponse{Text: "🔄 Отметка сброшена!"})
		return h.renderAttendanceCard(c, data, true)

	}

	return c.Respond()
}
