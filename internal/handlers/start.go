package handlers

import (
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"group-bot/internal/database"
	"group-bot/internal/models"

	tele "gopkg.in/telebot.v3"
)

type queueTask struct {
	fn   func()
	done chan struct{}
}

type BotHandler struct {
	DB          *sql.DB
	AdminID     int64
	AllowGuests bool

	mu            sync.RWMutex
	states        map[int64]string
	confirms      map[string]time.Time
	editTimers    map[int64]*time.Timer
	studentsCache map[int64]*models.Student
	studentsList  []models.Student
	ingressQueue  chan queueTask
}

func NewBotHandler(db *sql.DB, adminID int64, allowGuests bool) *BotHandler {
	h := &BotHandler{
		DB:            db,
		AdminID:       adminID,
		AllowGuests:   allowGuests,
		states:        make(map[int64]string),
		confirms:      make(map[string]time.Time),
		editTimers:    make(map[int64]*time.Timer),
		studentsCache: make(map[int64]*models.Student),
		ingressQueue:  make(chan queueTask, 2048),
	}
	h.ReloadStudentsCache()
	go h.runQueueWorker()
	return h
}

func (h *BotHandler) runQueueWorker() {
	for task := range h.ingressQueue {
		task.fn()
		close(task.done)
	}
}

func (h *BotHandler) enqueueMutation(fn func()) {
	task := queueTask{fn: fn, done: make(chan struct{})}
	h.ingressQueue <- task
	<-task.done
}

func (h *BotHandler) ReloadStudentsCache() {
	list, err := database.GetAllStudents(h.DB)
	if err != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.studentsCache = make(map[int64]*models.Student, len(list))
	h.studentsList = make([]models.Student, 0, len(list))
	for i := range list {
		s := list[i]
		h.studentsCache[s.TelegramID] = &s
		h.studentsList = append(h.studentsList, s)
	}
}

// GetCachedStudents возвращает отсортированный по имени список из памяти.
// Если кэш пуст — подгружает из БД.
func (h *BotHandler) GetCachedStudents() []models.Student {
	h.mu.RLock()
	if len(h.studentsList) > 0 {
		out := make([]models.Student, len(h.studentsList))
		copy(out, h.studentsList)
		h.mu.RUnlock()
		return out
	}
	h.mu.RUnlock()

	h.ReloadStudentsCache()

	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make([]models.Student, len(h.studentsList))
	copy(out, h.studentsList)
	return out
}

func (h *BotHandler) GetCachedStudent(tgID int64) (*models.Student, error) {
	h.mu.RLock()
	st, ok := h.studentsCache[tgID]
	h.mu.RUnlock()
	if ok {
		return st, nil
	}
	st, err := database.GetStudentByTelegramID(h.DB, tgID)
	if err == nil && st != nil {
		h.mu.Lock()
		h.studentsCache[tgID] = st
		found := false
		for _, x := range h.studentsList {
			if x.ID == st.ID {
				found = true
				break
			}
		}
		if !found {
			h.studentsList = append(h.studentsList, *st)
			sort.Slice(h.studentsList, func(i, j int) bool {
				return h.studentsList[i].FullName < h.studentsList[j].FullName
			})
		}
		h.mu.Unlock()
	}
	return st, err
}

func (h *BotHandler) checkConfirm(userID int64, actionKey string) bool {
	key := fmt.Sprintf("%d:%s", userID, actionKey)
	h.mu.Lock()
	defer h.mu.Unlock()

	now := time.Now()
	if last, ok := h.confirms[key]; ok && now.Sub(last) <= 5*time.Second {
		delete(h.confirms, key)
		return true
	}

	h.confirms[key] = now
	return false
}

func (h *BotHandler) setState(tgID int64, state string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if state == "" {
		delete(h.states, tgID)
	} else {
		h.states[tgID] = state
	}
}

func (h *BotHandler) getState(tgID int64) string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.states[tgID]
}

// HandleStart обрабатывает команду /start
func (h *BotHandler) HandleStart(c tele.Context) error {
	if c.Chat().Type != tele.ChatPrivate {
		return nil
	}

	tgID := c.Sender().ID
	student, err := h.GetCachedStudent(tgID)
	if err != nil {
		return c.Send("Ошибка при обращении к базе данных.")
	}

	if student == nil {
		return c.Send("⛔️ Доступ закрыт. Твоего Telegram ID нет в списке группы.\nЕсли ты сменил аккаунт — напиши старосте.")
	}
	rmMenu := &tele.ReplyMarkup{RemoveKeyboard: true}
	_ = c.Send("🧹 Убираю старую клавиатуру…", rmMenu)

	return h.sendMainMenu(c, student)
}

func (h *BotHandler) HandleText(c tele.Context) error {
	if c.Chat().Type != tele.ChatPrivate {
		return nil
	}

	tgID := c.Sender().ID
	state := h.getState(tgID)

	// Если ждали ручной ввод времени открытия очереди (ЧЧ:ММ)
	if strings.HasPrefix(state, "wait_queue_time:") {
		timeText := strings.TrimSpace(c.Text())
		entered, err := time.Parse("15:04", timeText)
		if err != nil {
			return c.Send("Неверный формат времени! Введи в формате `ЧЧ:ММ` (например: `20:30`):", tele.ModeMarkdown)
		}

		meta := strings.TrimPrefix(state, "wait_queue_time:")
		metaParts := strings.Split(meta, "|")
		selectedDateStr := todayMSK()
		pairNumStr := "1"
		if len(metaParts) > 0 && metaParts[0] != "" {
			selectedDateStr = metaParts[0]
		}
		if len(metaParts) > 1 {
			pairNumStr = metaParts[1]
		}

		nowM := nowMSK()
		todayStart := time.Date(nowM.Year(), nowM.Month(), nowM.Day(), 0, 0, 0, 0, mskLoc)
		selectedDate, errDate := time.ParseInLocation("2006-01-02", selectedDateStr, mskLoc)
		if errDate == nil {
			if selectedDate.Before(todayStart) {
				return c.Send("⏰ Эта дата уже прошла! Выбери дату заново:")
			}
			if selectedDate.Equal(todayStart) && entered.Hour()*60+entered.Minute() <= nowM.Hour()*60+nowM.Minute() {
				return c.Send("⏰ Это время уже прошло! Сейчас " + nowM.Format("15:04") + " по МСК. Введи время позже:")
			}
		}

		newMeta := fmt.Sprintf("%s|%s|%s %s", selectedDateStr, pairNumStr, selectedDateStr, timeText)
		h.setState(tgID, "wait_queue_title:"+newMeta)
		return c.Send("✍️ **Создание очереди (Шаг 4/4)**\nОтправь в чат **название предмета/очереди** (например: `АиСД защита праки`):", tele.ModeMarkdown)
	}

	// Если ждали название очереди
	if strings.HasPrefix(state, "wait_queue_title:") {
		title := strings.TrimSpace(c.Text())
		if len([]rune(title)) < 2 {
			return c.Send("Название слишком короткое, введи ещё раз:")
		}

		meta := strings.TrimPrefix(state, "wait_queue_title:")
		parts := strings.Split(meta, "|")
		date := parts[0]
		pairNum := 1
		fmt.Sscanf(parts[1], "%d", &pairNum)

		openAt := ""
		if len(parts) >= 3 && parts[2] != "now" {
			openAt = parts[2]
		}

		chatIDStr, _ := database.GetSetting(h.DB, "queue_chat_id")
		topicIDStr, _ := database.GetSetting(h.DB, "queue_topic_id")
		if chatIDStr == "" {
			h.setState(tgID, "")
			return c.Send("⚠️ Сначала привяжи топик в группе командой `/settopic`!", tele.ModeMarkdown)
		}

		var chatID int64
		var topicID int
		fmt.Sscanf(chatIDStr, "%d", &chatID)
		fmt.Sscanf(topicIDStr, "%d", &topicID)

		qID, err := database.CreateQueue(h.DB, title, date, pairNum, chatID, topicID, openAt)
		if err != nil {
			return c.Send("Ошибка при создании очереди в БД.")
		}
		h.setState(tgID, "")

		q, _ := database.GetQueueByID(h.DB, qID)
		if q == nil {
			return c.Send("Ошибка: очередь создана, но не найдена в БД.")
		}
		text := h.BuildQueueHTMLText(q)

		menu := &tele.ReplyMarkup{}
		if q.IsOpen {
			qIDStr := fmt.Sprintf("%d", q.ID)
			menu.Inline(
				menu.Row(
					menu.Data("➕ Записаться", "q_join", qIDStr),
					menu.Data("❌ Выйти", "q_leave", qIDStr),
				),
				menu.Row(
					menu.Data("⏬ Пропустить место", "q_skip", qIDStr),
				),
			)
		}

		sentMsg, err := c.Bot().Send(&tele.Chat{ID: chatID}, text, &tele.SendOptions{
			ThreadID:    topicID,
			ReplyMarkup: menu,
			ParseMode:   tele.ModeHTML,
		})
		if err != nil {
			return c.Send(fmt.Sprintf("Очередь «%s» создана, но не удалось отправить в топик: %v", title, err))
		}

		_ = database.UpdateQueueMessageID(h.DB, qID, sentMsg.ID)
		return c.Send(fmt.Sprintf("✅ Очередь **%s** успешно опубликована в топике!", escapeMD(title)), tele.ModeMarkdown)
	}

	return nil
}

func (h *BotHandler) sendOrEdit(c tele.Context, text string, opts ...interface{}) error {
	if c.Callback() != nil {
		err := c.Edit(text, opts...)
		if err == nil {
			return nil
		}
		if strings.Contains(strings.ToLower(err.Error()), "message is not modified") {
			return nil
		}
	}
	return c.Send(text, opts...)
}

func (h *BotHandler) sendMainMenu(c tele.Context, s *models.Student) error {
	menu := &tele.ReplyMarkup{}
	btnAttend := menu.Data("📅 Моя посещаемость", "nav_attend")
	btnQueues := menu.Data("📋 Очереди", "nav_queues")
	btnRatings := menu.Data("📊 Рейтинг ответов", "nav_ratings")
	btnProfile := menu.Data("👤 Мой профиль", "nav_profile")

	if s.Role == "admin" {
		btnAdmin := menu.Data("👑 Панель старосты", "nav_admin")
		menu.Inline(
			menu.Row(btnAttend, btnQueues),
			menu.Row(btnRatings, btnProfile),
			menu.Row(btnAdmin),
		)
	} else {
		menu.Inline(
			menu.Row(btnAttend, btnQueues),
			menu.Row(btnRatings, btnProfile),
		)
	}

	text := fmt.Sprintf("👋 Привет, **%s**!\nВыбери нужное действие:", escapeMD(s.FullName))
	return h.sendOrEdit(c, text, menu, tele.ModeMarkdown)
}

func (h *BotHandler) HandleNavCallback(c tele.Context) error {
	unique := strings.TrimSpace(c.Callback().Unique)
	_ = c.Respond()

	switch unique {
	case "nav_main":
		student, err := h.GetCachedStudent(c.Sender().ID)
		if err != nil || student == nil {
			return nil
		}
		return h.sendMainMenu(c, student)
	case "nav_attend":
		return h.HandleAttendanceMenu(c)
	case "nav_queues":
		return h.HandleQueuesMenu(c)
	case "nav_ratings":
		return h.HandleRatingsMenu(c)
	case "nav_profile":
		return h.HandleProfile(c)
	case "nav_admin":
		return h.HandleAdminMenu(c)
	}
	return nil
}

func (h *BotHandler) HandleProfile(c tele.Context) error {
	if c.Chat().Type != tele.ChatPrivate {
		return nil
	}

	student, err := h.GetCachedStudent(c.Sender().ID)
	if err != nil || student == nil {
		return nil
	}

	trustText := "👤 **Обычный режим**\n_Отмечайся на пары каждый учебный день или заранее на неделю вперёд._"
	if student.IsTrusted {
		statusNote := ""
		if student.Strikes > 0 {
			statusNote = fmt.Sprintf("\n⚠️ _Активные страйки: %d/3 (сброс через 14 дней без пропусков)_", student.Strikes)
		} else if student.WarnedOnce {
			statusNote = "\n⚠️ _Первое предупреждение уже использовано (0/3 страйков)_"
		}
		trustText = "⭐ **Надёжный студент**\n_Если не отметишься с утра, бот автоматически засчитает присутствие на всех парах. Отмечайся только при пропусках._" + statusNote
	}

	today := todayMSK()
	todayStatus := "⚠️ Не отмечен на сегодня"
	if student.IsIll {
		todayStatus = "🤒 **На больничном** (автопродление каждый день)"
	} else {
		att, _ := database.GetAttendance(h.DB, student.ID, today)
		if att != nil {
			switch att.Status {
			case "present":
				todayStatus = "✅ Буду весь день"
			case "absent":
				todayStatus = "❌ Отсутствую весь день"
			case "ill":
				todayStatus = "🤒 На больничном"
			case "partial":
				todayStatus = fmt.Sprintf("🕒 Буду на парах: %s", formatPairs(att.AttendedPairs))
			}
		} else if student.IsTrusted {
			todayStatus = "✅ Автоподтверждено (надёжный)"
		}
	}

	queues, _ := database.GetStudentActiveQueues(h.DB, student.ID)
	queuesText := "_Активных записей в очередях нет_"
	if len(queues) > 0 {
		var lines []string
		for _, q := range queues {
			lines = append(lines, fmt.Sprintf("• **%s** (%d пара) — место **#%d** из %d", escapeMD(q.Title), q.PairNumber, q.Position, q.TotalCount))
		}
		queuesText = strings.Join(lines, "\n")
	}

	remindLabel := "🔔 Напоминалка (08:00): ВКЛ"
	if !student.RemindEnabled {
		remindLabel = "🔕 Напоминалка (08:00): ВЫКЛ"
	}

	illLabel := "🤒 Я на больничном"
	if student.IsIll {
		illLabel = "✅ Я выздоровел"
	}

	menu := &tele.ReplyMarkup{}
	menu.Inline(
		menu.Row(menu.Data(illLabel, "prof_toggle_ill")),
		menu.Row(menu.Data(remindLabel, "prof_toggle_remind")),
		menu.Row(menu.Data("🔄 Обновить профиль", "prof_refresh")),
		menu.Row(menu.Data("⬅️ В главное меню", "nav_main")),
	)

	text := fmt.Sprintf(
		"👤 **Профиль: %s**\n\n%s\n\n📅 **Сегодня (%s):** %s\n📊 **Ответы:** ⚛️ Физика: **%d** | 📜 История: **%d**\n\n📋 **Мои активные очереди:**\n%s",
		escapeMD(student.FullName),
		trustText,
		nowMSK().Format("02.01"),
		todayStatus,
		student.PhysicsAnswers,
		student.HistoryAnswers,
		queuesText,
	)

	return h.sendOrEdit(c, text, menu, tele.ModeMarkdown)
}

func (h *BotHandler) HandleProfileCallback(c tele.Context) error {
	unique := strings.TrimSpace(c.Callback().Unique)
	student, err := h.GetCachedStudent(c.Sender().ID)
	if err != nil || student == nil {
		return c.Respond()
	}

	switch unique {
	case "prof_toggle_ill":
		if err := database.ToggleIll(h.DB, student.ID); err == nil {
			h.ReloadStudentsCache()
			today := todayMSK()
			updated, _ := h.GetCachedStudent(c.Sender().ID)
			if updated != nil && updated.IsIll {
				_ = database.SetAttendance(h.DB, student.ID, today, "ill", "", "auto")
				_ = c.Respond(&tele.CallbackResponse{Text: "Режим больничного включён"})
			} else {
				_ = database.ClearIllAttendance(h.DB, student.ID, today)
				_ = c.Respond(&tele.CallbackResponse{Text: "С выздоровлением! Режим отключён"})
			}
			h.RefreshQueuesForDate(c.Bot(), today)
		}

	case "prof_toggle_remind":
		if err := database.ToggleRemind(h.DB, student.ID); err == nil {
			h.ReloadStudentsCache()
			_ = c.Respond(&tele.CallbackResponse{Text: "Настройка напоминаний обновлена"})
		}
	case "prof_refresh":
		_ = c.Respond(&tele.CallbackResponse{Text: "Профиль обновлён"})
	}

	return h.HandleProfile(c)
}
