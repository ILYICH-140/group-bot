package handlers

import (
	"database/sql"
	"fmt"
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
		ingressQueue:  make(chan queueTask, 2048), // Буфер на 2048 одновременных нажатий
	}
	h.ReloadStudentsCache()
	go h.runQueueWorker()
	return h
}

// runQueueWorker строго последовательно (FIFO) обрабатывает мутации очередей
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
	for i := range list {
		s := list[i]
		h.studentsCache[s.TelegramID] = &s
	}
}

func (h *BotHandler) GetCachedStudent(tgID int64) (*models.Student, error) {
	h.mu.RLock()
	st, ok := h.studentsCache[tgID]
	h.mu.RUnlock()
	if ok {
		return st, nil
	}
	// Fallback в БД (например, если зашёл гость при ALLOW_GUESTS=true)
	st, err := database.GetStudentByTelegramID(h.DB, tgID)
	if err == nil && st != nil {
		h.mu.Lock()
		h.studentsCache[tgID] = st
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
	student, err := database.GetStudentByTelegramID(h.DB, tgID)
	if err != nil {
		return c.Send("Ошибка при обращении к базе данных.")
	}

	if student == nil {
		return c.Send("⛔️ Доступ закрыт. Твоего Telegram ID нет в списке группы.\nЕсли ты сменил аккаунт — напиши старосте.")
	}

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
		if _, err := time.Parse("15:04", timeText); err != nil {
			return c.Send("Неверный формат времени! Введи в формате `ЧЧ:ММ` (например: `20:30`):", tele.ModeMarkdown)
		}
		meta := strings.TrimPrefix(state, "wait_queue_time:")
		todayStr := time.Now().Format("2006-01-02")
		h.setState(tgID, fmt.Sprintf("wait_queue_title:%s|%s %s", meta, todayStr, timeText))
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
		if len(parts) == 3 && parts[2] != "now" {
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
		text := h.BuildQueueHTMLText(q)

		menu := &tele.ReplyMarkup{}
		if q.IsOpen {
			menu.Inline(menu.Row(
				menu.Data("➕ Записаться", "q_join", fmt.Sprintf("%d", q.ID)),
				menu.Data("❌ Выйти", "q_leave", fmt.Sprintf("%d", q.ID)),
			))
		}

		sentMsg, err := c.Bot().Send(&tele.Chat{ID: chatID}, text, &tele.SendOptions{
			ThreadID:    topicID,
			ReplyMarkup: menu,
			ParseMode:   tele.ModeHTML,
		})
		if err != nil {
			return c.Send(fmt.Sprintf("Очередь создана (#%d), но не удалось отправить в топик: %v", qID, err))
		}

		_ = database.UpdateQueueMessageID(h.DB, qID, sentMsg.ID)
		return c.Send(fmt.Sprintf("✅ Очередь **#%d %s** успешно опубликована в топике!", qID, title), tele.ModeMarkdown)
	}

	return nil
}

// sendMainMenu отправляет главное меню с кнопками в зависимости от роли
func (h *BotHandler) sendMainMenu(c tele.Context, s *models.Student) error {
	menu := &tele.ReplyMarkup{ResizeKeyboard: true}

	btnAttend := menu.Text("📅 Моя посещаемость")
	btnQueues := menu.Text("📋 Очереди")
	btnRatings := menu.Text("📊 Рейтинг ответов")

	if s.Role == "admin" {
		btnAdmin := menu.Text("👑 Панель старосты")
		menu.Reply(
			menu.Row(btnAttend, btnQueues),
			menu.Row(btnRatings),
			menu.Row(btnAdmin),
		)
	} else {
		menu.Reply(
			menu.Row(btnAttend, btnQueues),
			menu.Row(btnRatings),
		)
	}

	text := fmt.Sprintf("👋 Привет, **%s**!\nВыбери нужное действие в меню ниже:", s.FullName)
	return c.Send(text, menu, tele.ModeMarkdown)
}
