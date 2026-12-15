package handlers

import (
	"fmt"
	"strings"
	"time"

	"group-bot/internal/database"

	tele "gopkg.in/telebot.v3"
)

// HandleAdminMenu открывается при нажатии на "👑 Панель старосты"
func (h *BotHandler) HandleAdminMenu(c tele.Context) error {
	student, err := h.GetCachedStudent(c.Sender().ID)
	if err != nil || student == nil || student.Role != "admin" {
		return nil // Игнорируем, если нажал не админ
	}

	return h.renderAdminMenu(c, false)
}

func (h *BotHandler) renderAdminMenu(c tele.Context, isEdit bool) error {
	menu := &tele.ReplyMarkup{}

	btnSummary := menu.Data("📊 Сводка на сегодня", "adm_summary", "")
	btnManual := menu.Data("✍️ Отметить группу", "adm_manual_list", "")
	btnNewQueue := menu.Data("➕ Создать очередь", "q_new_start", "")
	btnManageQ := menu.Data("⚙️ Управление очередями", "q_list", "")
	btnRatings := menu.Data("📈 Баллы (Физ/Ист)", "adm_rate_pick", "")
	btnTrusted := menu.Data("🟢 Надёжные люди", "adm_trust_list", "")

	menu.Inline(
		menu.Row(btnSummary, btnManual),
		menu.Row(btnNewQueue, btnManageQ),
		menu.Row(btnRatings, btnTrusted),
		menu.Row(menu.Data("⬅️ В главное меню", "nav_main")),
	)

	text := "👑 **Панель старосты**\nВыбери инструмент управления группой:"
	if isEdit {
		return h.sendOrEdit(c, text, menu, tele.ModeMarkdown)
	}
	return h.sendOrEdit(c, text, menu, tele.ModeMarkdown)
}

// HandleAdminCallback обрабатывает нажатия внутри панели старосты
func (h *BotHandler) HandleAdminCallback(c tele.Context) error {
	student, err := h.GetCachedStudent(c.Sender().ID)
	if err != nil || student == nil || student.Role != "admin" {
		return c.Respond(&tele.CallbackResponse{Text: "Нет прав доступа"})
	}

	unique := strings.TrimSpace(c.Callback().Unique)
	data := strings.TrimSpace(c.Callback().Data)
	today := time.Now().Format("2006-01-02")

	switch unique {
	case "adm_back":
		_ = c.Respond()
		return h.renderAdminMenu(c, true)

	case "adm_summary":
		_ = c.Respond()
		students, err := database.GetAllStudents(h.DB)
		if err != nil {
			return h.sendOrEdit(c, "Ошибка загрузки списка группы.")
		}

		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("📊 **Сводка посещаемости на %s:**\n\n", formatDisplayDate(today)))

		presentCount := 0
		for i, s := range students {
			att, _ := database.GetAttendance(h.DB, s.ID, today)
			icon := "⏳"
			note := "не отметился"

			if s.IsTrusted && att == nil {
				icon = "✅"
				note = ""
				presentCount++
			} else if att != nil {
				switch att.Status {
				case "present":
					icon = "✅"
					note = ""
					presentCount++
				case "partial":
					icon = "🌗"
					note = formatPairs(att.AttendedPairs)
					presentCount++
				case "absent":
					icon = "❌"
					note = "отсутствует"
				case "ill":
					icon = "🤒"
					note = "больничный"
				}
			}

			selfBadge := ""
			if att != nil && att.MarkedBy == "self" {
				elapsed := formatElapsed(att.UpdatedAt)
				if elapsed != "" {
					selfBadge = fmt.Sprintf(" `✍️ %s`", elapsed)
				} else {
					selfBadge = " `✍️`"
				}
			}

			if note != "" {
				sb.WriteString(fmt.Sprintf("%d. %s **%s**%s — %s\n", i+1, icon, s.FullName, selfBadge, note))
			} else {
				sb.WriteString(fmt.Sprintf("%d. %s **%s**%s\n", i+1, icon, s.FullName, selfBadge))
			}

		}
		sb.WriteString(fmt.Sprintf("\nИтого на парах: **%d из %d**", presentCount, len(students)))

		menu := &tele.ReplyMarkup{}
		menu.Inline(menu.Row(menu.Data("⬅️ Назад", "adm_back", "")))
		return h.sendOrEdit(c, sb.String(), menu, tele.ModeMarkdown)

	case "adm_manual_list":
		_ = c.Respond()
		students, _ := database.GetAllStudents(h.DB)
		menu := &tele.ReplyMarkup{}
		var rows []tele.Row

		// Выводим фамилии по 2 в ряд для компактности
		for i := 0; i < len(students); i += 2 {
			s1 := students[i]
			btn1 := menu.Data(s1.FullName, "adm_man_pick", fmt.Sprintf("%d", s1.ID))
			if i+1 < len(students) {
				s2 := students[i+1]
				btn2 := menu.Data(s2.FullName, "adm_man_pick", fmt.Sprintf("%d", s2.ID))
				rows = append(rows, menu.Row(btn1, btn2))
			} else {
				rows = append(rows, menu.Row(btn1))
			}
		}
		rows = append(rows, menu.Row(menu.Data("⬅️ Назад", "adm_back", "")))
		menu.Inline(rows...)

		return h.sendOrEdit(c, "✍️ **Ручная отметка на сегодня**\nВыбери студента, чтобы изменить его статус:", menu, tele.ModeMarkdown)

	case "adm_man_pick":
		_ = c.Respond()
		menu := &tele.ReplyMarkup{}
		menu.Inline(
			menu.Row(menu.Data("✅ Весь день", "adm_man_set", data+"|present")),
			menu.Row(menu.Data("❌ Отсутствует", "adm_man_set", data+"|absent"), menu.Data("🤒 Больничный", "adm_man_set", data+"|ill")),
			menu.Row(menu.Data("⬅️ К списку", "adm_manual_list", "")),
		)
		return h.sendOrEdit(c, "Выбери статус для студента на сегодня:", menu, tele.ModeMarkdown)

	case "adm_man_set":
		parts := strings.Split(data, "|")
		if len(parts) == 2 {
			var targetID int64
			fmt.Sscanf(parts[0], "%d", &targetID)
			status := parts[1]
			pairs := ""
			if status == "present" {
				pairs = "all"
			}
			_ = database.SetAttendance(h.DB, targetID, today, status, pairs, "admin")
			h.RefreshQueuesForDate(c.Bot(), today)
		}

		_ = c.Respond(&tele.CallbackResponse{Text: "Статус обновлён!"})
		// Возвращаемся в список студентов
		c.Callback().Unique = "adm_manual_list"
		return h.HandleAdminCallback(c)

	case "adm_trust_list":
		_ = c.Respond()
		return h.renderTrustedList(c)

	case "adm_trust_toggle":
		var targetID int64
		fmt.Sscanf(data, "%d", &targetID)
		_ = database.ToggleTrusted(h.DB, targetID)
		_ = c.Respond(&tele.CallbackResponse{Text: "Статус доверия изменён!"})
		return h.renderTrustedList(c)

	case "adm_rate_pick":
		_ = c.Respond()
		menu := &tele.ReplyMarkup{}
		menu.Inline(
			menu.Row(
				menu.Data("⚛️ Баллы по Физике", "rate_edit", "physics"),
				menu.Data("📜 Баллы по Истории", "rate_edit", "history"),
			),
			menu.Row(
				menu.Data("🔄 Сбросить тему: Физика", "rate_reset", "physics"),
				menu.Data("🔄 Сбросить тему: История", "rate_reset", "history"),
			),
			menu.Row(menu.Data("⬅️ Назад в панель", "adm_back", "")),
		)
		return h.sendOrEdit(c, "📈 **Управление баллами (Физика / История)**\nВыбери действие:", menu, tele.ModeMarkdown)

	}

	return c.Respond()
}

func (h *BotHandler) renderTrustedList(c tele.Context) error {
	students, _ := database.GetAllStudents(h.DB)
	menu := &tele.ReplyMarkup{}
	var rows []tele.Row

	for i := 0; i < len(students); i += 2 {
		s1 := students[i]
		lbl1 := "⚪ " + s1.FullName
		if s1.IsTrusted {
			lbl1 = "🟢 " + s1.FullName
		}
		btn1 := menu.Data(lbl1, "adm_trust_toggle", fmt.Sprintf("%d", s1.ID))

		if i+1 < len(students) {
			s2 := students[i+1]
			lbl2 := "⚪ " + s2.FullName
			if s2.IsTrusted {
				lbl2 = "🟢 " + s2.FullName
			}
			btn2 := menu.Data(lbl2, "adm_trust_toggle", fmt.Sprintf("%d", s2.ID))
			rows = append(rows, menu.Row(btn1, btn2))
		} else {
			rows = append(rows, menu.Row(btn1))
		}
	}
	rows = append(rows, menu.Row(menu.Data("⬅️ Назад", "adm_back", "")))
	menu.Inline(rows...)

	return h.sendOrEdit(c, "🟢 **Надёжные люди**\nНажми на фамилию, чтобы включить/выключить авто-присутствие:", menu, tele.ModeMarkdown)
}
