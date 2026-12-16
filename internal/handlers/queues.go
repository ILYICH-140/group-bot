package handlers

import (
	"fmt"
	"html"
	"log"
	"strconv"
	"strings"
	"time"

	"group-bot/internal/database"
	"group-bot/internal/models"

	tele "gopkg.in/telebot.v3"
)

func (h *BotHandler) HandleSetTopic(c tele.Context) error {
	log.Printf("[SETTOPIC] chat=%d type=%s thread=%d user=%d", c.Chat().ID, c.Chat().Type, c.Message().ThreadID, c.Sender().ID)

	if c.Chat().Type == tele.ChatPrivate {
		return c.Send("Эту команду нужно отправить прямо в нужный топик группового чата!")
	}

	student, err := h.GetCachedStudent(c.Sender().ID)
	if err != nil || student == nil || student.Role != "admin" {
		return nil
	}

	chatID := fmt.Sprintf("%d", c.Chat().ID)
	topicID := fmt.Sprintf("%d", c.Message().ThreadID)

	_ = database.SetSetting(h.DB, "queue_chat_id", chatID)
	_ = database.SetSetting(h.DB, "queue_topic_id", topicID)

	_, err = c.Bot().Send(c.Chat(), "✅ Топик успешно привязан! Новые очереди будут публиковаться сюда.", &tele.SendOptions{
		ThreadID: c.Message().ThreadID,
	})
	return err
}

func (h *BotHandler) HandleQueuesMenu(c tele.Context) error {
	student, err := h.GetCachedStudent(c.Sender().ID)
	if err != nil || student == nil {
		return nil
	}
	return h.renderQueuesList(c, student)
}

func (h *BotHandler) renderQueuesList(c tele.Context, student *models.Student) error {
	queues, err := database.GetRecentQueues(h.DB)
	if err != nil {
		return c.Send("Ошибка загрузки очередей.")
	}

	menu := &tele.ReplyMarkup{}
	var rows []tele.Row

	for _, q := range queues {
		statusIcon := "🔓"
		if q.OpenAt != "" {
			statusIcon = "⏳"
		} else if !q.IsOpen {
			statusIcon = "🔒"
		}
		label := fmt.Sprintf("%s %s (%s)", statusIcon, q.Title, formatDisplayDate(q.LessonDate))
		rows = append(rows, menu.Row(menu.Data(label, "q_view", fmt.Sprintf("%d", q.ID))))
	}

	if student.Role == "admin" {
		rows = append(rows, menu.Row(menu.Data("⬅️ В панель старосты", "adm_back", "")))
	}
	rows = append(rows, menu.Row(menu.Data("⬅️ В главное меню", "nav_main")))

	menu.Inline(rows...)
	text := "📋 **Очереди на сдачу**\nВыбери очередь для просмотра или управления:"
	if len(queues) == 0 {
		text = "📋 **Очереди на сдачу**\nПока не создано ни одной очереди."
	}

	return h.sendOrEdit(c, text, menu, tele.ModeMarkdown)
}

func (h *BotHandler) HandleQueueCallback(c tele.Context) error {
	unique := strings.TrimSpace(c.Callback().Unique)

	if unique == "q_join" || unique == "q_leave" || unique == "q_skip" || unique == "q_kick" {
		var resErr error
		h.enqueueMutation(func() {
			resErr = h.handleQueueCallbackSafe(c)
		})
		return resErr
	}
	return h.handleQueueCallbackSafe(c)
}

func (h *BotHandler) handleQueueCallbackSafe(c tele.Context) error {
	unique := strings.TrimSpace(c.Callback().Unique)
	data := strings.TrimSpace(c.Callback().Data)

	student, err := h.GetCachedStudent(c.Sender().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "Ошибка БД"})
	}
	// Если пользователя нет в базе, но он нажал кнопку внутри группового чата — регистрируем его автоматически!
	if student == nil && h.AllowGuests && c.Chat().Type != tele.ChatPrivate {
		name := strings.TrimSpace(c.Sender().FirstName + " " + c.Sender().LastName)
		if name == "" {
			name = c.Sender().Username
		}
		_ = database.CreateStudent(h.DB, c.Sender().ID, name, "student")
		student, _ = h.GetCachedStudent(c.Sender().ID)
	}
	if student == nil {
		return c.Respond(&tele.CallbackResponse{Text: "Тебя нет в списке группы!", ShowAlert: true})
	}

	switch unique {
	case "q_list":
		_ = c.Respond()
		return h.renderQueuesList(c, student)

	case "q_join":
		qID, _ := strconv.ParseInt(data, 10, 64)
		q, err := database.GetQueueByID(h.DB, qID)
		if err != nil || q == nil {
			return c.Respond(&tele.CallbackResponse{Text: "Очередь не найдена"})
		}
		if !q.IsOpen {
			return c.Respond(&tele.CallbackResponse{Text: "🔒 Запись в эту очередь закрыта!", ShowAlert: true})
		}
		if err := database.JoinQueue(h.DB, qID, student.ID); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
		}
		_ = c.Respond(&tele.CallbackResponse{Text: "✅ Ты записан в очередь!"})
		return h.RefreshTopicQueueMessage(c.Bot(), q)

	case "q_leave":
		qID, _ := strconv.ParseInt(data, 10, 64)
		q, err := database.GetQueueByID(h.DB, qID)
		if err != nil || q == nil {
			return c.Respond(&tele.CallbackResponse{Text: "Очередь не найдена"})
		}
		if !q.IsOpen {
			return c.Respond(&tele.CallbackResponse{Text: "🔒 Запись закрыта!", ShowAlert: true})
		}
		if !h.checkConfirm(c.Sender().ID, "leave:"+data) {
			return c.Respond(&tele.CallbackResponse{Text: "⚠️ Нажми «Выйти» ещё раз за 5 сек!", ShowAlert: true})
		}
		if err := database.LeaveQueue(h.DB, qID, student.ID); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
		}
		_ = c.Respond(&tele.CallbackResponse{Text: "Ты вышел из очереди"})
		return h.RefreshTopicQueueMessage(c.Bot(), q)

	case "q_skip":
		qID, _ := strconv.ParseInt(data, 10, 64)
		q, err := database.GetQueueByID(h.DB, qID)
		if err != nil || q == nil {
			return c.Respond(&tele.CallbackResponse{Text: "Очередь не найдена"})
		}
		if !q.IsOpen {
			return c.Respond(&tele.CallbackResponse{Text: "🔒 Запись закрыта!", ShowAlert: true})
		}
		if !h.checkConfirm(c.Sender().ID, "skip:"+data) {
			return c.Respond(&tele.CallbackResponse{Text: "⚠️ Нажми «Пропустить» ещё раз за 5 сек!", ShowAlert: true})
		}
		if err := database.SkipOnePosition(h.DB, qID, student.ID); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
		}
		_ = c.Respond(&tele.CallbackResponse{Text: "⏬ Ты пропустил 1 место"})
		return h.RefreshTopicQueueMessage(c.Bot(), q)

	case "q_new_start":
		if student.Role != "admin" {
			return c.Respond()
		}
		_ = c.Respond()
		now := nowMSK()
		menu := &tele.ReplyMarkup{}
		var rows []tele.Row
		for i := 0; i < 6; i++ {
			d := now.AddDate(0, 0, i)
			rows = append(rows, menu.Row(menu.Data(d.Format("02.01.2006"), "q_new_date", d.Format("2006-01-02"))))
		}
		rows = append(rows, menu.Row(menu.Data("⬅️ Отмена", "q_list", "")))
		menu.Inline(rows...)
		return h.sendOrEdit(c, "📅 **Создание очереди (Шаг 1/4)**\nВыбери дату проведения пары:", menu, tele.ModeMarkdown)

	case "q_new_date":
		if student.Role != "admin" {
			return c.Respond()
		}
		_ = c.Respond()
		menu := &tele.ReplyMarkup{}
		var rows []tele.Row
		for i := 1; i <= 6; i += 2 {
			n1 := fmt.Sprintf("%d", i)
			n2 := fmt.Sprintf("%d", i+1)
			rows = append(rows, menu.Row(
				menu.Data(pairTimes[n1], "q_new_pair", data+"|"+n1),
				menu.Data(pairTimes[n2], "q_new_pair", data+"|"+n2),
			))
		}
		menu.Inline(rows...)
		return h.sendOrEdit(c, "⏰ **Создание очереди (Шаг 2/4)**\nВыбери время проведения пары:", menu, tele.ModeMarkdown)

	case "q_new_pair":
		if student.Role != "admin" {
			return c.Respond()
		}
		_ = c.Respond()

		// data = "lessonDate|pairNum"
		parts := strings.SplitN(data, "|", 2)
		lessonDate := todayMSK()
		if len(parts) > 0 && parts[0] != "" {
			lessonDate = parts[0]
		}
		pairPart := "1"
		if len(parts) == 2 && parts[1] != "" {
			pairPart = parts[1]
		}
		baseMeta := lessonDate + "|" + pairPart

		nowM := nowMSK()
		dateSuffix := ""
		if lessonDate != todayMSK() {
			dateSuffix = " (" + formatDisplayDate(lessonDate) + ")"
		}

		menu := &tele.ReplyMarkup{}
		rows := []tele.Row{
			menu.Row(menu.Data("🚀 Открыть сразу", "q_new_open", baseMeta+"|now")),
		}

		var timeBtns []tele.Btn
		for _, hm := range []string{"19:00", "20:00", "21:00"} {
			// Для сегодняшней даты не показываем уже прошедшее время
			if lessonDate == todayMSK() {
				hhmm := strings.Split(hm, ":")
				var hh, mm int
				fmt.Sscanf(hhmm[0], "%d", &hh)
				fmt.Sscanf(hhmm[1], "%d", &mm)
				if hh*60+mm <= nowM.Hour()*60+nowM.Minute() {
					continue
				}
			}
			timeBtns = append(timeBtns, menu.Data("⏰ В "+hm+dateSuffix, "q_new_open", baseMeta+"|"+lessonDate+" "+hm))
		}

		for i := 0; i < len(timeBtns); i += 2 {
			if i+1 < len(timeBtns) {
				rows = append(rows, menu.Row(timeBtns[i], timeBtns[i+1]))
			} else {
				rows = append(rows, menu.Row(timeBtns[i]))
			}
		}

		rows = append(rows, menu.Row(menu.Data("⌨️ Своё время (ЧЧ:ММ)", "q_new_open", baseMeta+"|custom")))
		rows = append(rows, menu.Row(menu.Data("⬅️ Отмена", "q_list", "")))
		menu.Inline(rows...)

		return h.sendOrEdit(c, "⏳ **Создание очереди (Шаг 3/4)**\nКогда открыть запись для студентов?", menu, tele.ModeMarkdown)

	case "q_new_open":
		if student.Role != "admin" {
			return c.Respond()
		}
		_ = c.Respond()
		parts := strings.Split(data, "|")
		// parts: [lessonDate, pairNum, openMode]
		if len(parts) < 3 {
			return c.Respond()
		}
		if parts[2] == "custom" {
			h.setState(c.Sender().ID, fmt.Sprintf("wait_queue_time:%s|%s", parts[0], parts[1]))
			return h.sendOrEdit(c, fmt.Sprintf("⌨️ Введи время открытия записи на **%s** в формате `ЧЧ:ММ` (например: `20:30`):", formatDisplayDate(parts[0])), tele.ModeMarkdown)
		}
		h.setState(c.Sender().ID, "wait_queue_title:"+data)
		return h.sendOrEdit(c, "✍️ **Создание очереди (Шаг 4/4)**\nОтправь в чат **название предмета/очереди** (например: `АиСД защита праки`):", tele.ModeMarkdown)

	case "q_view":
		qID, _ := strconv.ParseInt(data, 10, 64)
		q, err := database.GetQueueByID(h.DB, qID)
		if err != nil || q == nil {
			return c.Respond(&tele.CallbackResponse{Text: "Очередь не найдена"})
		}
		_ = c.Respond()
		return h.renderQueueManageCard(c, student, q)

	case "q_toggle":
		if student.Role != "admin" {
			return c.Respond()
		}
		if !h.checkConfirm(c.Sender().ID, "toggle:"+data) {
			return c.Respond(&tele.CallbackResponse{Text: "⚠️ Нажми ещё раз за 5 сек!", ShowAlert: true})
		}
		qID, _ := strconv.ParseInt(data, 10, 64)
		_ = database.ToggleQueueOpen(h.DB, qID)
		q, _ := database.GetQueueByID(h.DB, qID)
		if q == nil {
			return c.Respond(&tele.CallbackResponse{Text: "Очередь уже удалена", ShowAlert: true})
		}
		_ = c.Respond(&tele.CallbackResponse{Text: "Статус изменён!"})
		_ = h.RefreshTopicQueueMessage(c.Bot(), q)
		return h.renderQueueManageCard(c, student, q)

	case "q_refresh":
		qID, _ := strconv.ParseInt(data, 10, 64)
		q, _ := database.GetQueueByID(h.DB, qID)
		if q == nil {
			return c.Respond(&tele.CallbackResponse{Text: "Очередь уже удалена", ShowAlert: true})
		}
		_ = c.Respond(&tele.CallbackResponse{Text: "🔄 Обновлено!"})
		_ = h.RefreshTopicQueueMessage(c.Bot(), q)
		return h.renderQueueManageCard(c, student, q)

	case "q_del":
		if student.Role != "admin" {
			return c.Respond()
		}
		if !h.checkConfirm(c.Sender().ID, "del:"+data) {
			return c.Respond(&tele.CallbackResponse{Text: "⚠️ Нажми «Удалить» ещё раз за 5 сек!", ShowAlert: true})
		}
		qID, _ := strconv.ParseInt(data, 10, 64)
		q, _ := database.GetQueueByID(h.DB, qID)
		if q != nil && q.ChatID != 0 && q.MessageID != 0 {
			_ = c.Bot().Delete(&tele.Message{ID: q.MessageID, Chat: &tele.Chat{ID: q.ChatID}})
		}
		_ = database.DeleteQueue(h.DB, qID)
		_ = c.Respond(&tele.CallbackResponse{Text: "🗑 Очередь удалена!"})
		return h.renderQueuesList(c, student)

	case "q_members":
		if student.Role != "admin" {
			return c.Respond()
		}
		_ = c.Respond()
		qID, _ := strconv.ParseInt(data, 10, 64)
		q, _ := database.GetQueueByID(h.DB, qID)
		if q == nil {
			return c.Respond(&tele.CallbackResponse{Text: "Очередь уже удалена", ShowAlert: true})
		}
		participants, _ := database.GetQueueParticipants(h.DB, q)

		menu := &tele.ReplyMarkup{}
		var rows []tele.Row
		for _, p := range participants {
			rows = append(rows, menu.Row(menu.Data(fmt.Sprintf("❌ %d. %s", p.Position, p.FullName), "q_kick", fmt.Sprintf("%d|%d", qID, p.EntryID))))
		}
		rows = append(rows, menu.Row(menu.Data("⬅️ Назад", "q_view", data)))
		menu.Inline(rows...)
		return h.sendOrEdit(c, "👥 **Участники**\nНажми дважды за 5 сек на фамилию для удаления:", menu, tele.ModeMarkdown)

	case "q_kick":
		if student.Role != "admin" {
			return c.Respond()
		}
		if !h.checkConfirm(c.Sender().ID, "kick:"+data) {
			return c.Respond(&tele.CallbackResponse{Text: "⚠️ Нажми ещё раз за 5 сек для удаления!", ShowAlert: true})
		}
		parts := strings.Split(data, "|")
		if len(parts) == 2 {
			qID, _ := strconv.ParseInt(parts[0], 10, 64)
			entryID, _ := strconv.ParseInt(parts[1], 10, 64)
			_ = database.RemoveEntryByID(h.DB, qID, entryID)
			q, _ := database.GetQueueByID(h.DB, qID)
			if q == nil {
				return c.Respond(&tele.CallbackResponse{Text: "Очередь уже удалена", ShowAlert: true})
			}
			_ = h.RefreshTopicQueueMessage(c.Bot(), q)
			_ = c.Respond(&tele.CallbackResponse{Text: "Удалён!"})
			c.Callback().Data = parts[0]
			c.Callback().Unique = "q_members"
			return h.handleQueueCallbackSafe(c)
		}
	}

	return c.Respond()
}

func (h *BotHandler) renderQueueManageCard(c tele.Context, student *models.Student, q *models.Queue) error {
	text := h.BuildQueueHTMLText(q)
	menu := &tele.ReplyMarkup{}
	var rows []tele.Row

	if student.Role == "admin" {
		toggleLabel := "🔒 Закрыть запись"
		if !q.IsOpen {
			toggleLabel = "🔓 Открыть запись"
		}
		qIDStr := fmt.Sprintf("%d", q.ID)
		rows = append(rows,
			menu.Row(menu.Data(toggleLabel, "q_toggle", qIDStr), menu.Data("🔄 Обновить", "q_refresh", qIDStr)),
			menu.Row(menu.Data("👥 Участники", "q_members", qIDStr), menu.Data("🗑 Удалить очередь", "q_del", qIDStr)),
		)
	}
	rows = append(rows, menu.Row(menu.Data("⬅️ К списку очередей", "q_list", "")))
	menu.Inline(rows...)

	return h.sendOrEdit(c, text, menu, tele.ModeHTML)
}

func (h *BotHandler) BuildQueueHTMLText(q *models.Queue) string {
	participants, _ := database.GetQueueParticipants(h.DB, q)

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("<b>%s</b>\n", html.EscapeString(q.Title)))
	sb.WriteString(fmt.Sprintf("📅 Дата: %s (%s)\n", formatDisplayDate(q.LessonDate), pairTimes[fmt.Sprintf("%d", q.PairNumber)]))

	if !q.IsOpen && q.OpenAt != "" {
		openTime := q.OpenAt
		if len(q.OpenAt) >= 16 {
			openTime = q.OpenAt[11:16]
		}
		sb.WriteString(fmt.Sprintf("⏳ <b>Запись откроется автоматически в %s!</b>\n", openTime))
		return sb.String()
	}

	statusStr := "🟢 Запись открыта"
	if !q.IsOpen {
		statusStr = "🔒 Запись закрыта"
	}
	sb.WriteString(fmt.Sprintf("Статус: %s\n\n", statusStr))

	if len(participants) == 0 {
		sb.WriteString("<i>Список пока пуст. Нажми «Записаться» ниже!</i>")
	} else {
		for _, p := range participants {
			warn := ""
			if !p.IsPresent {
				warn = " ⚠️ <i>[Нет на паре]</i>"
			}
			timeTag := ""
			if elapsed := formatElapsed(p.JoinedAt); elapsed != "" {
				timeTag = fmt.Sprintf(" <code>%s</code>", elapsed)
			}
			sb.WriteString(fmt.Sprintf("%d. <a href=\"tg://user?id=%d\">%s</a>%s%s\n", p.Position, p.TelegramID, html.EscapeString(p.FullName), timeTag, warn))
		}
	}

	return sb.String()
}

func (h *BotHandler) RefreshTopicQueueMessage(b *tele.Bot, q *models.Queue) error {
	if q == nil || q.ChatID == 0 || q.MessageID == 0 {
		return nil
	}

	h.mu.Lock()
	if timer, exists := h.editTimers[q.ID]; exists {
		timer.Stop()
	}

	qID := q.ID
	h.editTimers[qID] = time.AfterFunc(1500*time.Millisecond, func() {
		h.mu.Lock()
		delete(h.editTimers, qID)
		h.mu.Unlock()

		freshQ, err := database.GetQueueByID(h.DB, qID)
		if err == nil && freshQ != nil {
			_ = h.executeTopicQueueRefresh(b, freshQ)
		}
	})
	h.mu.Unlock()

	return nil
}

func (h *BotHandler) executeTopicQueueRefresh(b *tele.Bot, q *models.Queue) error {
	text := h.BuildQueueHTMLText(q)
	menu := &tele.ReplyMarkup{}
	if q.IsOpen {
		qIDStr := fmt.Sprintf("%d", q.ID)
		menu.Inline(
			menu.Row(
				menu.Data("➕ Встать в очередь", "q_join", qIDStr),
				menu.Data("❌ Выйти", "q_leave", qIDStr),
			),
			menu.Row(
				menu.Data("⏬ Пропустить место", "q_skip", qIDStr),
			),
		)
	}

	msg := &tele.Message{
		ID:   q.MessageID,
		Chat: &tele.Chat{ID: q.ChatID},
	}
	_, err := b.Edit(msg, text, menu, tele.ModeHTML)
	return err
}

// RefreshQueuesForDate перерисовывает в топике все открытые очереди на указанную дату
func (h *BotHandler) RefreshQueuesForDate(b *tele.Bot, date string) {
	queues, err := database.GetOpenQueuesByDate(h.DB, date)
	if err != nil {
		return
	}
	for _, q := range queues {
		_ = h.RefreshTopicQueueMessage(b, &q)
	}
}
