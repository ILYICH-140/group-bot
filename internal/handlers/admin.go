package handlers

import (
	"fmt"
	"strings"

	"group-bot/internal/database"
	"group-bot/internal/models"

	tele "gopkg.in/telebot.v3"
)

// HandleAdminMenu открывается при нажатии на "👑 Панель старосты"
func (h *BotHandler) HandleAdminMenu(c tele.Context) error {
	student, err := h.GetCachedStudent(c.Sender().ID)
	if err != nil || student == nil || student.Role != "admin" {
		return nil
	}

	return h.renderAdminMenu(c)
}

func (h *BotHandler) renderAdminMenu(c tele.Context) error {
	menu := &tele.ReplyMarkup{}

	btnSummary := menu.Data("📊 Сводка на сегодня", "adm_summary", "")
	btnManual := menu.Data("✍️ Отметить группу", "adm_manual_list", "")
	btnNewQueue := menu.Data("➕ Создать очередь", "q_new_start", "")
	btnManageQ := menu.Data("⚙️ Управление очередями", "q_list", "")
	btnRatings := menu.Data("📈 Баллы (Физ/Ист)", "adm_rate_pick", "")
	btnTrusted := menu.Data("🟢 Надёжные люди", "adm_trust_list", "")
	btnSchedule := menu.Data("🗓 График учёбы / Каникулы", "adm_schedule_menu", "")
	btnWeekly := menu.Data("📉 Отчёт за неделю", "adm_weekly_report", "")
	btnStrikes := menu.Data("⚠️ Страйки", "adm_strikes_list", "")

	menu.Inline(
		menu.Row(btnSummary, btnManual),
		menu.Row(btnNewQueue, btnManageQ),
		menu.Row(btnRatings, btnTrusted),
		menu.Row(btnSchedule, btnWeekly),
		menu.Row(btnStrikes),
		menu.Row(menu.Data("⬅️ В главное меню", "nav_main")),
	)

	text := "👑 **Панель старосты**\nВыбери инструмент управления группой:"
	return h.sendOrEdit(c, text, menu, tele.ModeMarkdown)
}

func (h *BotHandler) HandleAdminCallback(c tele.Context) error {
	student, err := h.GetCachedStudent(c.Sender().ID)
	if err != nil || student == nil || student.Role != "admin" {
		return c.Respond(&tele.CallbackResponse{Text: "Нет прав доступа"})
	}

	unique := strings.TrimSpace(c.Callback().Unique)
	data := strings.TrimSpace(c.Callback().Data)
	today := todayMSK()

	switch unique {
	case "adm_back":
		_ = c.Respond()
		return h.renderAdminMenu(c)

	case "adm_toggle_day":
		cur, _ := database.GetSetting(h.DB, "study_weekdays")
		if cur == "" {
			cur = "1,2,3,4,5,6"
		}
		active := make(map[string]bool)
		for _, d := range strings.Split(cur, ",") {
			if d != "" {
				active[d] = true
			}
		}
		if active[data] {
			delete(active, data)
		} else {
			active[data] = true
		}

		var updated []string
		for _, d := range []string{"1", "2", "3", "4", "5", "6", "0"} {
			if active[d] {
				updated = append(updated, d)
			}
		}
		_ = database.SetSetting(h.DB, "study_weekdays", strings.Join(updated, ","))
		_ = c.Respond(&tele.CallbackResponse{Text: "График обновлён!"})
		return h.renderScheduleMenu(c)

	case "adm_summary":
		_ = c.Respond()
		students, err := database.GetAllStudents(h.DB)
		if err != nil {
			return h.sendOrEdit(c, "Ошибка загрузки списка группы.")
		}

		records, _ := database.GetAttendanceRange(h.DB, today, today)
		attMap := make(map[int64]*models.Attendance, len(records))
		for i := range records {
			attMap[records[i].StudentID] = &records[i]
		}

		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("📊 **Сводка посещаемости на %s:**\n\n", formatDisplayDate(today)))

		presentCount := 0
		for i, s := range students {
			att := attMap[s.ID]
			icon := "⏳"

			if s.IsTrusted && att == nil {
				icon = "✅"
				presentCount++
			} else if att != nil {
				switch att.Status {
				case "present":
					icon = "✅"
					presentCount++
				case "partial":
					icon = "🌗"
					presentCount++
				case "absent":
					icon = "❌"
				case "ill":
					icon = "🤒"
				}
			}

			extra := ""
			if att != nil && att.Status == "partial" {
				extra = fmt.Sprintf(" (%s)", formatPairs(att.AttendedPairs))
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

			sb.WriteString(fmt.Sprintf("%d. %s **%s**%s%s\n", i+1, icon, escapeMD(s.FullName), selfBadge, extra))
		}
		sb.WriteString(fmt.Sprintf("\nИтого на парах: **%d из %d**", presentCount, len(students)))

		menu := &tele.ReplyMarkup{}
		menu.Inline(menu.Row(menu.Data("⬅️ Назад", "adm_back", "")))
		return h.sendOrEdit(c, sb.String(), menu, tele.ModeMarkdown)

	case "adm_manual_list":
		_ = c.Respond()
		students, _ := database.GetAllStudents(h.DB)

		records, _ := database.GetAttendanceRange(h.DB, today, today)
		attMap := make(map[int64]*models.Attendance, len(records))
		for i := range records {
			attMap[records[i].StudentID] = &records[i]
		}

		menu := &tele.ReplyMarkup{}
		var rows []tele.Row

		getStatusIcon := func(s models.Student) string {
			att := attMap[s.ID]
			if att == nil {
				if s.IsTrusted {
					return "✅ "
				}
				return "⏳ "
			}
			switch att.Status {
			case "present":
				return "✅ "
			case "partial":
				return "🌗 "
			case "absent":
				return "❌ "
			case "ill":
				return "🤒 "
			}
			return "⏳ "
		}

		for i := 0; i < len(students); i += 2 {
			s1 := students[i]
			btn1 := menu.Data(getStatusIcon(s1)+s1.FullName, "adm_man_pick", fmt.Sprintf("%d", s1.ID))
			if i+1 < len(students) {
				s2 := students[i+1]
				btn2 := menu.Data(getStatusIcon(s2)+s2.FullName, "adm_man_pick", fmt.Sprintf("%d", s2.ID))
				rows = append(rows, menu.Row(btn1, btn2))
			} else {
				rows = append(rows, menu.Row(btn1))
			}
		}
		rows = append(rows, menu.Row(menu.Data("⬅️ В панель старосты", "adm_back", "")))
		menu.Inline(rows...)

		return h.sendOrEdit(c, "✍️ **Ручная отметка на сегодня**\nВыбери студента, чтобы изменить его статус:", menu, tele.ModeMarkdown)

	case "adm_man_pick":
		_ = c.Respond()
		var targetID int64
		fmt.Sscanf(data, "%d", &targetID)

		targetName := "Студент"
		trustBadge := ""
		currentStatus := "⏳ Не отметился"

		students, _ := database.GetAllStudents(h.DB)
		for _, s := range students {
			if s.ID == targetID {
				targetName = s.FullName
				if s.IsTrusted {
					trustBadge = " ⭐"
					currentStatus = "✅ Весь день (авто)"
				}
				break
			}
		}

		if att, _ := database.GetAttendance(h.DB, targetID, today); att != nil {
			switch att.Status {
			case "present":
				currentStatus = "✅ Весь день"
			case "partial":
				currentStatus = fmt.Sprintf("🌗 Частично (%s)", formatPairs(att.AttendedPairs))
			case "absent":
				currentStatus = "❌ Отсутствует"
			case "ill":
				currentStatus = "🤒 Больничный"
			}
		}

		menu := &tele.ReplyMarkup{}
		menu.Inline(
			menu.Row(menu.Data("✅ Весь день", "adm_man_set", data+"|present")),
			menu.Row(menu.Data("❌ Отсутствует", "adm_man_set", data+"|absent"), menu.Data("🤒 Больничный", "adm_man_set", data+"|ill")),
			menu.Row(menu.Data("⬅️ К списку", "adm_manual_list", "")),
		)
		text := fmt.Sprintf(
			"✍️ **Ручная отметка (%s)**\nСтудент: **%s**%s\nТекущий статус: **%s**\n\nВыбери новый статус:",
			formatDisplayDate(today), escapeMD(targetName), trustBadge, currentStatus,
		)
		return h.sendOrEdit(c, text, menu, tele.ModeMarkdown)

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
		c.Callback().Unique = "adm_manual_list"
		return h.HandleAdminCallback(c)

	case "adm_strikes_list":
		_ = c.Respond()
		return h.renderStrikesList(c)

	case "adm_strikes_add":
		var targetID int64
		fmt.Sscanf(data, "%d", &targetID)

		strikes, revoked, err := database.AddStrike(h.DB, targetID)
		if err == nil {
			h.ReloadStudentsCache()

			students, _ := database.GetAllStudents(h.DB)
			var tgID int64
			for _, st := range students {
				if st.ID == targetID {
					tgID = st.TelegramID
					break
				}
			}

			if tgID != 0 {
				recipient := &tele.User{ID: tgID}
				if revoked {
					_, _ = c.Bot().Send(recipient, "🚫 **Статус «Надёжный студент» снят (3/3 страйков).**\nТеперь тебе снова нужно отмечаться на пары самостоятельно в боте.", tele.ModeMarkdown)
				} else if strikes > 0 {
					_, _ = c.Bot().Send(recipient, fmt.Sprintf("⚠️ **Страйк (%d/3) по статусу «Надёжный»:**\nЗафиксирован пропуск без предварительной отметки. При получении 3 страйков статус «Надёжный» отключится автоматически. (Сброс через 14 дней без нарушений).", strikes), tele.ModeMarkdown)
				}
			}
		}

		_ = c.Respond(&tele.CallbackResponse{Text: "Страйк выписан"})
		return h.renderStrikesList(c)

	case "adm_strikes_remove":
		var targetID int64
		fmt.Sscanf(data, "%d", &targetID)

		_, _ = database.RemoveStrike(h.DB, targetID)
		h.ReloadStudentsCache()

		_ = c.Respond(&tele.CallbackResponse{Text: "Страйк снят"})
		return h.renderStrikesList(c)

	case "adm_trust_list":
		_ = c.Respond()
		return h.renderTrustedList(c)

	case "adm_trust_toggle":
		var targetID int64
		fmt.Sscanf(data, "%d", &targetID)
		_ = database.ToggleTrusted(h.DB, targetID)
		h.ReloadStudentsCache()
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

	case "adm_weekly_report":
		_ = c.Respond()
		now := nowMSK()
		offset := (int(now.Weekday()) + 6) % 7
		monday := now.AddDate(0, 0, -offset)
		saturday := monday.AddDate(0, 0, 5)

		startStr := monday.Format("2006-01-02")
		endStr := saturday.Format("2006-01-02")

		students, _ := database.GetAllStudents(h.DB)
		records, _ := database.GetAttendanceRange(h.DB, startStr, endStr)

		attMap := make(map[int64]map[string]string)
		for _, r := range records {
			if attMap[r.StudentID] == nil {
				attMap[r.StudentID] = make(map[string]string)
			}
			attMap[r.StudentID][r.LessonDate] = r.Status
		}

		studyWeekdays, _ := database.GetSetting(h.DB, "study_weekdays")
		if studyWeekdays == "" {
			studyWeekdays = "1,2,3,4,5,6"
		}
		active := make(map[string]bool)
		for _, d := range strings.Split(studyWeekdays, ",") {
			if d != "" {
				active[d] = true
			}
		}

		var passedDates []string
		for d := 0; d < 7; d++ {
			dayDate := monday.AddDate(0, 0, d)
			dayStr := dayDate.Format("2006-01-02")
			if dayStr > today {
				break
			}
			if active[fmt.Sprintf("%d", int(dayDate.Weekday()))] {
				passedDates = append(passedDates, dayStr)
			}
		}

		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("📈 **Отчёт посещаемости за неделю**\n_(%s — %s, учтено дней: %d)_\n\n", monday.Format("02.01"), saturday.Format("02.01"), len(passedDates)))

		for i, s := range students {
			presentDays, absentDays, illDays := 0, 0, 0
			for _, dStr := range passedDates {
				st := ""
				if attMap[s.ID] != nil {
					st = attMap[s.ID][dStr]
				}
				switch st {
				case "present", "partial":
					presentDays++
				case "absent":
					absentDays++
				case "ill":
					illDays++
				case "":
					if s.IsIll {
						illDays++
					} else if s.IsTrusted {
						presentDays++
					} else {
						absentDays++
					}
				}
			}
			sb.WriteString(fmt.Sprintf("%d. **%s** — ✅ %d | ❌ %d | 🤒 %d\n", i+1, escapeMD(s.FullName), presentDays, absentDays, illDays))
		}

		menu := &tele.ReplyMarkup{}
		menu.Inline(menu.Row(menu.Data("⬅️ В панель старосты", "adm_back", "")))
		return h.sendOrEdit(c, sb.String(), menu, tele.ModeMarkdown)

	case "adm_schedule_menu":
		_ = c.Respond()
		return h.renderScheduleMenu(c)

	case "adm_toggle_vacation":
		cur, _ := database.GetSetting(h.DB, "vacation_mode")
		if cur == "1" {
			_ = database.SetSetting(h.DB, "vacation_mode", "0")
			_ = c.Respond(&tele.CallbackResponse{Text: "Обычный учебный режим включён!"})
		} else {
			_ = database.SetSetting(h.DB, "vacation_mode", "1")
			_ = c.Respond(&tele.CallbackResponse{Text: "🏖 Режим каникул/сессии включён!"})
		}
		return h.renderScheduleMenu(c)
	case "adm_strikes_noop":
		return c.Respond()
	}

	return c.Respond()
}

func (h *BotHandler) renderStrikesList(c tele.Context) error {
	students, _ := database.GetAllStudents(h.DB)
	menu := &tele.ReplyMarkup{}
	var rows []tele.Row

	for _, s := range students {
		label := fmt.Sprintf("%s (%d)", s.FullName, s.Strikes)
		if !s.IsTrusted && s.Strikes == 0 {
			// обычный студент без страйков — всё равно показываем, но без +1
		}
		if s.IsTrusted {
			rows = append(rows, menu.Row(
				menu.Data(label, "adm_strikes_noop", ""),
				menu.Data("+1", "adm_strikes_add", fmt.Sprintf("%d", s.ID)),
				menu.Data("-1", "adm_strikes_remove", fmt.Sprintf("%d", s.ID)),
			))
		} else {
			rows = append(rows, menu.Row(
				menu.Data(label, "adm_strikes_noop", ""),
				menu.Data("-1", "adm_strikes_remove", fmt.Sprintf("%d", s.ID)),
			))
		}
	}
	rows = append(rows, menu.Row(menu.Data("⬅️ В панель старосты", "adm_back", "")))
	menu.Inline(rows...)

	return h.sendOrEdit(c, "⚠️ **Страйки**\n+1 — выписать страйк (только для надёжных), −1 — снять один страйк:", menu, tele.ModeMarkdown)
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

func (h *BotHandler) renderScheduleMenu(c tele.Context) error {
	cur, _ := database.GetSetting(h.DB, "study_weekdays")
	if cur == "" {
		cur = "1,2,3,4,5,6"
	}
	active := make(map[string]bool)
	for _, d := range strings.Split(cur, ",") {
		active[d] = true
	}

	dayBtn := func(code, name string, m *tele.ReplyMarkup) tele.Btn {
		icon := "❌ "
		if active[code] {
			icon = "✅ "
		}
		return m.Data(icon+name, "adm_toggle_day", code)
	}

	vacation, _ := database.GetSetting(h.DB, "vacation_mode")
	vacBtnText := "🏖 Каникулы / Сессия: ВЫКЛ"
	if vacation == "1" {
		vacBtnText = "🏖 Каникулы / Сессия: ВКЛ (рассылка на паузе)"
	}

	menu := &tele.ReplyMarkup{}
	menu.Inline(
		menu.Row(dayBtn("1", "Пн", menu), dayBtn("2", "Вт", menu), dayBtn("3", "Ср", menu), dayBtn("4", "Чт", menu)),
		menu.Row(dayBtn("5", "Пт", menu), dayBtn("6", "Сб", menu), dayBtn("0", "Вс", menu)),
		menu.Row(menu.Data(vacBtnText, "adm_toggle_vacation", "")),
		menu.Row(menu.Data("⬅️ В панель старосты", "adm_back", "")),
	)

	text := "🗓 **График учёбы и рассылки**\n\n" +
		"• Выбери учебные дни недели — в дни с `❌` утренняя рассылка в 08:00 приходить не будет.\n" +
		"• **Каникулы / Сессия:** ставит на паузу все утренние уведомления для всей группы."
	return h.sendOrEdit(c, text, menu, tele.ModeMarkdown)
}
