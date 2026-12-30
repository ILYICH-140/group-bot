package telegram

import (
	"context"
	"fmt"
	"html"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mymmrac/telego"
	th "github.com/mymmrac/telego/telegohandler"

	"group-bot/internal/application"
	"group-bot/internal/domain"
)

type Handler struct {
	bot     *telego.Bot
	svc     *application.Service
	ownerID int64

	botUsername string
	mu          sync.Mutex
	states      map[int64]string
	confirm     map[string]time.Time
	panelMsgID  map[int64]int
}

func NewHandler(bot *telego.Bot, svc *application.Service, ownerID int64, botUsername string) *Handler {
	return &Handler{
		bot:         bot,
		svc:         svc,
		ownerID:     ownerID,
		botUsername: botUsername,
		states:      make(map[int64]string),
		confirm:     make(map[string]time.Time),
		panelMsgID:  make(map[int64]int),
	}
}

func (h *Handler) now() time.Time { return h.svc.Now().In(domain.MSK()) }
func (h *Handler) today() string  { return h.now().Format("2006-01-02") }

func (h *Handler) OnMessage(ctx *th.Context, msg telego.Message) error {
	return h.handleMessage(ctx, msg)
}

func (h *Handler) OnCallback(ctx *th.Context, query telego.CallbackQuery) error {
	return h.handleCallback(ctx, query)
}

func (h *Handler) handleMessage(ctx context.Context, msg telego.Message) error {
	var tgID int64
	var first, last, username string
	if msg.From != nil {
		tgID = msg.From.ID
		first = msg.From.FirstName
		last = msg.From.LastName
		username = msg.From.Username
	}
	text := strings.TrimSpace(msg.Text)
	if text == "" {
		return nil
	}

	if msg.Chat.Type != telego.ChatTypePrivate {
		cmd, _ := parseCommand(text)
		if cmd == "settopic" {
			return h.handleSetTopic(ctx, msg, tgID)
		}
		return nil
	}

	if strings.HasPrefix(text, "/") {
		cmd, args := parseCommand(text)
		switch cmd {
		case "start":
			return h.handleStart(ctx, msg.Chat.ID, tgID)
		case "join":
			return h.handleJoin(ctx, msg.Chat.ID, tgID, args, first, last, username)
		case "invite":
			return h.handleInvite(ctx, msg.Chat.ID, tgID, args)
		case "settopic":
			return h.reply(ctx, msg.Chat.ID, "Эту команду нужно отправить прямо в нужный топик группового чата!")
		case "panel":
			return h.handlePanel(ctx, msg.Chat.ID, tgID)
		case "newgroup":
			return h.handleNewGroup(ctx, msg.Chat.ID, tgID, args)
		case "groups":
			return h.handleGroups(ctx, msg.Chat.ID, tgID)
		case "delgroup":
			return h.handleDelGroup(ctx, msg.Chat.ID, tgID, args)
		case "admin_invite":
			return h.handleAdminInvite(ctx, msg.Chat.ID, tgID, args)
		default:
			return nil
		}
	}
	if st := h.getState(tgID); st != "" {
		switch {
		case st == "own_create_group":
			return h.handleOwnerCreateGroup(ctx, msg.Chat.ID, tgID, text)
		case st == "own_wait_invite_group":
			return h.handleOwnerInviteGroup(ctx, msg.Chat.ID, tgID, text)
		case st == "own_wait_delete_group":
			return h.handleOwnerDeleteGroup(ctx, msg.Chat.ID, tgID, text)
		case strings.HasPrefix(st, "rename_wait_name|"):
			return h.handleRenameName(ctx, msg.Chat.ID, tgID, st, text)
		}
	}
	if meta := h.getState(tgID); strings.HasPrefix(meta, "queue|") {
		return h.handleQueueTitle(ctx, msg.Chat.ID, tgID, meta, text)
	}
	return nil
}

func parseCommand(text string) (cmd, args string) {
	if !strings.HasPrefix(text, "/") {
		return "", ""
	}
	parts := strings.SplitN(text, " ", 2)
	cmd = strings.TrimPrefix(parts[0], "/")
	if i := strings.Index(cmd, "@"); i >= 0 {
		cmd = cmd[:i]
	}
	if len(parts) == 2 {
		args = strings.TrimSpace(parts[1])
	}
	return cmd, args
}

func (h *Handler) getState(tgID int64) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.states[tgID]
}
func (h *Handler) setState(tgID int64, state string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if state == "" {
		delete(h.states, tgID)
	} else {
		h.states[tgID] = state
	}
}
func (h *Handler) confirmOnce(tgID int64, key string) bool {
	full := fmt.Sprintf("%d|%s", tgID, key)
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	if t, ok := h.confirm[full]; ok && now.Sub(t) <= 5*time.Second {
		delete(h.confirm, full)
		return true
	}
	h.confirm[full] = now
	return false
}

func (h *Handler) send(ctx context.Context, chatID int64, threadID int, text string, markup *telego.InlineKeyboardMarkup) (*telego.Message, error) {
	p := &telego.SendMessageParams{
		ChatID:    telego.ChatID{ID: chatID},
		Text:      text,
		ParseMode: telego.ModeHTML,
	}
	if threadID != 0 {
		p.MessageThreadID = threadID
	}
	if markup != nil {
		p.ReplyMarkup = markup
	}
	return h.bot.SendMessage(ctx, p)
}

func (h *Handler) reply(ctx context.Context, chatID int64, text string) error {
	_, err := h.send(ctx, chatID, 0, text, nil)
	return err
}

func (h *Handler) edit(ctx context.Context, chatID int64, msgID int, text string, markup *telego.InlineKeyboardMarkup) error {
	p := &telego.EditMessageTextParams{
		ChatID:    telego.ChatID{ID: chatID},
		MessageID: msgID,
		Text:      text,
		ParseMode: telego.ModeHTML,
	}
	if markup != nil {
		p.ReplyMarkup = markup
	}
	_, err := h.bot.EditMessageText(ctx, p)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "message is not modified") {
		return nil
	}
	return err
}

func (h *Handler) showPanel(ctx context.Context, chatID, tgID int64, text string, markup *telego.InlineKeyboardMarkup) error {
	h.mu.Lock()
	msgID := h.panelMsgID[tgID]
	h.mu.Unlock()

	if msgID != 0 {
		if err := h.edit(ctx, chatID, msgID, text, markup); err == nil {
			return nil
		}
	}
	msg, err := h.send(ctx, chatID, 0, text, markup)
	if err != nil {
		return err
	}
	h.mu.Lock()
	h.panelMsgID[tgID] = msg.MessageID
	h.mu.Unlock()
	return nil
}

func (h *Handler) sendPanel(ctx context.Context, chatID, tgID int64, text string, markup *telego.InlineKeyboardMarkup) error {
	msg, err := h.send(ctx, chatID, 0, text, markup)
	if err != nil {
		return err
	}
	h.mu.Lock()
	h.panelMsgID[tgID] = msg.MessageID
	h.mu.Unlock()
	return nil
}

func (h *Handler) answer(ctx context.Context, id, text string, alert bool) {
	_ = h.bot.AnswerCallbackQuery(ctx, &telego.AnswerCallbackQueryParams{
		CallbackQueryID: id, Text: text, ShowAlert: alert,
	})
}

func errorText(err error) string {
	switch {
	case err == nil:
		return ""
	case strings.Contains(err.Error(), "already a member"):
		return "Ты уже в этой группе"
	case strings.Contains(err.Error(), "invite"):
		return "Инвайт недействителен, просрочен или исчерпан"
	case strings.Contains(err.Error(), "unauthorized"):
		return "Нет прав"
	case strings.Contains(err.Error(), "queue is closed"):
		return "🔒 Запись в очередь закрыта"
	case strings.Contains(err.Error(), "already in queue"):
		return "Ты уже в очереди"
	case strings.Contains(err.Error(), "not in queue"):
		return "Тебя нет в очереди"
	case strings.Contains(err.Error(), "last in queue"):
		return "Ты и так последний"
	case strings.Contains(err.Error(), "topic is not set"):
		return "Сначала привяжи топик командой /settopic"
	case strings.Contains(err.Error(), "student not found"):
		return "Студент не найден"
	case strings.Contains(err.Error(), "multiple memberships"):
		return "Ты состоишь в нескольких группах — обратись к владельцу"
	case strings.Contains(err.Error(), "not found"):
		return "Не найдено"
	default:
		return "Ошибка: " + err.Error()
	}
}

// ---------- Commands ----------

func (h *Handler) handleStart(ctx context.Context, chatID, tgID int64) error {
	if tgID == h.ownerID {
		if st, err := h.svc.StudentByTelegram(ctx, tgID); err == nil {
			text, markup := mainMenu(st)
			return h.sendPanel(ctx, chatID, tgID, text, markup)
		}
		text := "👑 Ты владелец. Открой /panel, чтобы управлять группами."
		return h.sendPanel(ctx, chatID, tgID, text, nil)
	}
	st, err := h.svc.StudentByTelegram(ctx, tgID)
	if err != nil {
		return h.sendPanel(ctx, chatID, tgID, noAccessText, nil)
	}
	text, markup := mainMenu(st)
	return h.sendPanel(ctx, chatID, tgID, text, markup)
}

func (h *Handler) handleJoin(ctx context.Context, chatID, tgID int64, args, first, last, username string) error {
	code := strings.TrimSpace(args)
	if code == "" {
		return h.reply(ctx, chatID, "Отправь код так: <code>/join ABC123</code>")
	}
	name := strings.TrimSpace(first + " " + last)
	if name == "" {
		name = username
	}
	if _, err := h.svc.JoinByInvite(ctx, code, tgID, name, username); err != nil {
		return h.reply(ctx, chatID, errorText(err))
	}
	st, _ := h.svc.StudentByTelegram(ctx, tgID)
	text, markup := mainMenu(st)
	return h.sendPanel(ctx, chatID, tgID, "✅ Ты в группе!\n\n"+text, markup)
}

func (h *Handler) handleInvite(ctx context.Context, chatID, tgID int64, args string) error {
	st, err := h.svc.StudentByTelegram(ctx, tgID)
	if err != nil {
		return h.reply(ctx, chatID, noAccessText)
	}
	maxUses := 50
	ttl := 24 * time.Hour
	if strings.TrimSpace(args) == "1" {
		maxUses = 1
		ttl = 7 * 24 * time.Hour
	}
	inv, err := h.svc.CreateInvite(ctx, application.CreateInviteInput{
		GroupID: st.GroupID, ActorTelegramID: tgID,
		Role: domain.RoleStudent, MaxUses: maxUses, TTL: ttl,
	})
	if err != nil {
		return h.reply(ctx, chatID, errorText(err))
	}
	text := fmt.Sprintf("🎟 Инвайт-код: <code>%s</code>\nИспользований: до %d\nСрок: %s",
		inv.Code, inv.MaxUses, humanTTL(ttl))
	return h.reply(ctx, chatID, text)
}

func humanTTL(d time.Duration) string {
	if d >= 24*time.Hour {
		return fmt.Sprintf("%d дн.", int(d.Hours()/24))
	}
	return fmt.Sprintf("%d ч.", int(d.Hours()))
}

func (h *Handler) handlePanel(ctx context.Context, chatID, tgID int64) error {
	if tgID == h.ownerID {
		hasAdmin := h.hasAdminGroup(ctx, tgID)
		text, markup := ownerRootPanel(hasAdmin)
		return h.sendPanel(ctx, chatID, tgID, text, markup)
	}
	st, err := h.svc.StudentByTelegram(ctx, tgID)
	if err != nil {
		return h.reply(ctx, chatID, noAccessText)
	}
	if !st.CanManage() {
		return h.reply(ctx, chatID, "Нет прав")
	}
	text, markup := adminSetupPanel("nav|main")
	return h.sendPanel(ctx, chatID, tgID, text, markup)
}

func (h *Handler) hasAdminGroup(ctx context.Context, tgID int64) bool {
	list, err := h.svc.FindStudentsByTelegram(ctx, tgID)
	if err != nil {
		return false
	}
	for _, s := range list {
		if s.CanManage() {
			return true
		}
	}
	return false
}

func (h *Handler) handleSetTopic(ctx context.Context, msg telego.Message, tgID int64) error {
	if msg.MessageThreadID == 0 {
		_, err := h.send(ctx, msg.Chat.ID, 0, "Эту команду нужно отправить внутри топика.", nil)
		return err
	}
	st, err := h.svc.StudentByTelegram(ctx, tgID)
	if err != nil || !st.CanManage() {
		return nil
	}
	if err := h.svc.SetGroupTopic(ctx, st.GroupID, tgID, msg.Chat.ID, msg.MessageThreadID); err != nil {
		_, err2 := h.send(ctx, msg.Chat.ID, msg.MessageThreadID, errorText(err), nil)
		return err2
	}
	_, err = h.send(ctx, msg.Chat.ID, msg.MessageThreadID, "✅ Топик привязан! Новые очереди будут публиковаться сюда.", nil)
	return err
}

// ---------- Owner ----------

func (h *Handler) handleNewGroup(ctx context.Context, chatID, tgID int64, args string) error {
	if tgID != h.ownerID {
		return h.reply(ctx, chatID, "Только владелец может создавать группы")
	}
	title := strings.TrimSpace(args)
	g, err := h.svc.CreateGroup(ctx, title)
	if err != nil {
		return h.reply(ctx, chatID, errorText(err))
	}
	return h.reply(ctx, chatID, fmt.Sprintf("✅ Группа создана: <b>%s</b>\nID: <code>%d</code>\nТеперь создай инвайт для старосты: <code>/admin_invite %d</code>",
		html.EscapeString(g.Title), g.ID, g.ID))
}

func (h *Handler) handleGroups(ctx context.Context, chatID, tgID int64) error {
	if tgID != h.ownerID {
		return h.reply(ctx, chatID, "Только владелец")
	}
	list, err := h.svc.Groups(ctx)
	if err != nil {
		return h.reply(ctx, chatID, errorText(err))
	}
	if len(list) == 0 {
		return h.reply(ctx, chatID, "Групп пока нет.")
	}
	var sb strings.Builder
	sb.WriteString("👥 <b>Группы:</b>\n\n")
	for _, g := range list {
		sb.WriteString(fmt.Sprintf("• <b>%s</b> (id=%d) chat=%d topic=%d\n",
			html.EscapeString(g.Title), g.ID, g.ChatID, g.TopicID))
	}
	return h.reply(ctx, chatID, sb.String())
}

func (h *Handler) handleDelGroup(ctx context.Context, chatID, tgID int64, args string) error {
	if tgID != h.ownerID {
		return h.reply(ctx, chatID, "Только владелец")
	}
	id, err := strconv.ParseInt(strings.TrimSpace(args), 10, 64)
	if err != nil {
		return h.reply(ctx, chatID, "Формат: /delgroup ID")
	}
	if err := h.svc.DeleteGroup(ctx, id); err != nil {
		return h.reply(ctx, chatID, errorText(err))
	}
	return h.reply(ctx, chatID, "🗑 Группа удалена")
}

func (h *Handler) handleAdminInvite(ctx context.Context, chatID, tgID int64, args string) error {
	if tgID != h.ownerID {
		return h.reply(ctx, chatID, "Только владелец")
	}
	gid, err := strconv.ParseInt(strings.TrimSpace(args), 10, 64)
	if err != nil {
		return h.reply(ctx, chatID, "Формат: /admin_invite ID_ГРУППЫ")
	}
	if _, err := h.svc.Group(ctx, gid); err != nil {
		return h.reply(ctx, chatID, "Группа не найдена")
	}
	inv, err := h.svc.CreateInvite(ctx, application.CreateInviteInput{
		GroupID: gid, ActorTelegramID: tgID,
		Role: domain.RoleAdmin, MaxUses: 1, TTL: 7 * 24 * time.Hour,
	})
	if err != nil {
		return h.reply(ctx, chatID, errorText(err))
	}
	return h.reply(ctx, chatID, fmt.Sprintf("🎟 Инвайт старосты для группы %d:\n<code>%s</code>\nДействует 7 дней, одноразовый.", gid, inv.Code))
}

func (h *Handler) handleOwnerCreateGroup(ctx context.Context, chatID, tgID int64, title string) error {
	if tgID != h.ownerID {
		return nil
	}
	g, err := h.svc.CreateGroup(ctx, title)
	if err != nil {
		return h.reply(ctx, chatID, errorText(err))
	}
	h.setState(tgID, "")
	return h.showPanel(ctx, chatID, tgID, fmt.Sprintf("✅ Группа создана: <b>%s</b> (id=%d)", html.EscapeString(g.Title), g.ID), kb(
		row(b("🎟 Инвайт старосте", "own|invite|"+strconv.FormatInt(g.ID, 10))),
		row(b("⬅️ К группам", "own|groups")),
	))
}

func (h *Handler) handleOwnerInviteGroup(ctx context.Context, chatID, tgID int64, args string) error {
	if tgID != h.ownerID {
		return nil
	}
	gid, err := strconv.ParseInt(strings.TrimSpace(args), 10, 64)
	if err != nil {
		return h.reply(ctx, chatID, "Нужен числовой id группы. Попробуй ещё раз:")
	}
	g, err := h.svc.Group(ctx, gid)
	if err != nil {
		return h.reply(ctx, chatID, "Группа не найдена. Попробуй ещё раз:")
	}
	inv, err := h.svc.CreateInvite(ctx, application.CreateInviteInput{
		GroupID: gid, ActorTelegramID: tgID,
		Role: domain.RoleAdmin, MaxUses: 1, TTL: 7 * 24 * time.Hour,
	})
	if err != nil {
		h.setState(tgID, "")
		return h.reply(ctx, chatID, errorText(err))
	}
	h.setState(tgID, "")
	return h.reply(ctx, chatID, fmt.Sprintf(
		"🎟 <b>Инвайт для старосты группы «%s»</b>\n\nОтправь боту @%s:\n\n<code>/join %s</code>\n\nОдноразовый, действует 7 дней.",
		html.EscapeString(g.Title), h.botUsername, inv.Code,
	))
}

func (h *Handler) handleOwnerDeleteGroup(ctx context.Context, chatID, tgID int64, args string) error {
	if tgID != h.ownerID {
		return nil
	}
	gid, err := strconv.ParseInt(strings.TrimSpace(args), 10, 64)
	if err != nil {
		return h.reply(ctx, chatID, "Нужен числовой id группы. Попробуй ещё раз:")
	}
	g, err := h.svc.Group(ctx, gid)
	if err != nil {
		return h.reply(ctx, chatID, "Группа не найдена. Попробуй ещё раз:")
	}
	h.setState(tgID, "")
	return h.showPanel(ctx, chatID, tgID,
		fmt.Sprintf("🗑 Точно удалить группу <b>%s</b> (id=%d)?", html.EscapeString(g.Title), g.ID),
		kb(
			row(b("Да, удалить", "own|delete_yes|"+strconv.FormatInt(g.ID, 10)), b("Отмена", "own|delete_no|"+strconv.FormatInt(g.ID, 10))),
		),
	)
}

// ---------- Callbacks ----------

func (h *Handler) handleCallback(ctx context.Context, query telego.CallbackQuery) error {
	data := query.Data
	parts := strings.Split(data, "|")
	if len(parts) < 2 {
		h.answer(ctx, query.ID, "", false)
		return nil
	}
	tgID := query.From.ID
	var chatID int64
	var msgID int
	var chatType string
	if query.Message != nil {
		chatID = query.Message.GetChat().ID
		msgID = query.Message.GetMessageID()
		chatType = query.Message.GetChat().Type
	}
	edit := func(text string, markup *telego.InlineKeyboardMarkup) error {
		if chatID == 0 || msgID == 0 {
			return nil
		}
		return h.edit(ctx, chatID, msgID, text, markup)
	}

	toast := ""
	alert := false
	err := h.routeCallback(ctx, query, parts, tgID, chatID, chatType, edit, &toast, &alert)
	if err != nil {
		toast = errorText(err)
		alert = true
	}
	h.answer(ctx, query.ID, toast, alert)
	return nil
}

func (h *Handler) routeCallback(
	ctx context.Context,
	query telego.CallbackQuery,
	parts []string,
	tgID, chatID int64,
	chatType string,
	edit func(string, *telego.InlineKeyboardMarkup) error,
	toast *string,
	alert *bool,
) error {
	switch parts[0] {
	case "nav":
		return h.cbNav(ctx, tgID, parts[1], edit)
	case "att":
		return h.cbAttendance(ctx, tgID, parts, edit, toast)
	case "prof":
		return h.cbProfile(ctx, tgID, parts[1], edit)
	case "adm":
		return h.cbAdmin(ctx, tgID, parts, edit)
	case "q":
		return h.cbQueue(ctx, tgID, chatID, chatType, parts, edit, toast, alert)
	case "own":
		return h.cbOwner(ctx, tgID, parts, edit, toast, alert)
	}
	return nil
}

func (h *Handler) cbNav(ctx context.Context, tgID int64, action string, edit func(string, *telego.InlineKeyboardMarkup) error) error {
	switch action {
	case "main":
		st, err := h.svc.StudentByTelegram(ctx, tgID)
		if err != nil {
			return err
		}
		text, markup := mainMenu(st)
		return edit(text, markup)
	case "att":
		return h.showAttendance(ctx, tgID, h.today(), edit)
	case "queues":
		return h.showQueuesList(ctx, tgID, edit)
	case "profile":
		return h.showProfile(ctx, tgID, edit)
	case "manage":
		return h.showGroupManagePanel(ctx, tgID, edit)
	}
	return nil
}

func mainMenu(st domain.Student) (string, *telego.InlineKeyboardMarkup) {
	text := fmt.Sprintf("👋 Привет, <b>%s</b>!\nВыбери действие:", html.EscapeString(st.FullName))
	rows := [][]telego.InlineKeyboardButton{
		row(b("📅 Моя посещаемость", "nav|att"), b("📋 Очереди", "nav|queues")),
		row(b("👤 Мой профиль", "nav|profile")),
	}
	if st.CanManage() {
		rows = append(rows, row(b("⚙️ Управление группой", "nav|manage")))
	}
	return text, kb(rows...)
}

func ownerRootPanel(hasAdmin bool) (string, *telego.InlineKeyboardMarkup) {
	rows := [][]telego.InlineKeyboardButton{
		row(b("👑 Панель владельца", "own|panel")),
	}
	if hasAdmin {
		rows = append(rows, row(b("👑 Панель старосты", "adm|setup")))
	}
	return "👑 <b>Панель управления</b>\nВыбери панель:", kb(rows...)
}

func adminSetupPanel(backCallback string) (string, *telego.InlineKeyboardMarkup) {
	rows := [][]telego.InlineKeyboardButton{
		row(b("✏️ Изменить ФИО", "adm|rename"), b("🎭 Назначить роль", "adm|roles")),
		row(b("🎟 Инвайт студентам", "adm|invite_students")),
	}
	if backCallback != "" {
		rows = append(rows, row(b("⬅️ Назад", backCallback)))
	}
	return "👑 <b>Панель старосты</b>\nВыбери действие:", kb(rows...)
}
func (h *Handler) cbAttendance(ctx context.Context, tgID int64, parts []string, edit func(string, *telego.InlineKeyboardMarkup) error, toast *string) error {
	action := parts[1]
	switch action {
	case "set":
		if len(parts) < 4 {
			return nil
		}
		date, status := parts[2], domain.AttendanceStatus(parts[3])
		if err := h.svc.SetAttendance(ctx, tgID, date, status, ""); err != nil {
			return err
		}
		*toast = "Статус сохранён"
		return h.showAttendance(ctx, tgID, date, edit)
	case "reset":
		if len(parts) < 3 {
			return nil
		}
		date := parts[2]
		if err := h.svc.ResetAttendance(ctx, tgID, date); err != nil {
			return err
		}
		*toast = "Отметка сброшена"
		return h.showAttendance(ctx, tgID, date, edit)
	case "pickdate":
		text, markup := pickDateMenu(h.now())
		return edit(text, markup)
	case "pick", "open":
		if len(parts) < 3 {
			return nil
		}
		return h.showAttendance(ctx, tgID, parts[2], edit)
	case "part":
		if len(parts) < 3 {
			return nil
		}
		return h.showPartial(ctx, tgID, parts[2], nil, edit)
	case "partt":
		if len(parts) < 5 {
			return nil
		}
		date, selCSV := parts[2], parts[3]
		pair, _ := strconv.Atoi(parts[4])
		selected := parseSelected(selCSV)
		selected[pair] = !selected[pair]
		return h.showPartial(ctx, tgID, date, selected, edit)
	case "parts":
		if len(parts) < 4 {
			return nil
		}
		date, selCSV := parts[2], strings.TrimSpace(parts[3])
		if selCSV == "" {
			return fmt.Errorf("выбери хотя бы одну пару")
		}
		if err := h.svc.SetAttendance(ctx, tgID, date, domain.StatusPartial, selCSV); err != nil {
			return err
		}
		*toast = "Сохранено"
		return h.showAttendance(ctx, tgID, date, edit)
	}
	return nil
}

func parseSelected(s string) map[int]bool {
	m := map[int]bool{}
	for _, p := range strings.Split(s, ",") {
		if p == "" {
			continue
		}
		if n, err := strconv.Atoi(p); err == nil {
			m[n] = true
		}
	}
	return m
}

func selectedCSV(m map[int]bool) string {
	var out []string
	for i := 1; i <= 6; i++ {
		if m[i] {
			out = append(out, strconv.Itoa(i))
		}
	}
	return strings.Join(out, ",")
}

func pickDateMenu(now time.Time) (string, *telego.InlineKeyboardMarkup) {
	var rows [][]telego.InlineKeyboardButton
	for i := 0; i < 7; i++ {
		d := now.AddDate(0, 0, i)
		label := domain.FormatWeekday(d)
		if i == 0 {
			label = "Сегодня — " + d.Format("02.01")
		}
		rows = append(rows, row(b(label, "att|pick|"+d.Format("2006-01-02"))))
	}
	rows = append(rows, row(b("⬅️ Назад", "nav|att")))
	return "🗓 <b>Выбери дату</b>:", kb(rows...)
}

func attendanceCard(st domain.Student, date string, att domain.Attendance, has bool, now time.Time) (string, *telego.InlineKeyboardMarkup) {
	status := "⏳ Ещё не отмечено"
	if st.IsTrusted && !has {
		status = "✅ Весь день (авто)"
	} else if has {
		switch att.Status {
		case domain.StatusPresent:
			status = "✅ Присутствую (весь день)"
		case domain.StatusPartial:
			status = "🌗 Частично (буду: " + domain.FormatPairsList(att.AttendedPairs) + ")"
		case domain.StatusAbsent:
			status = "❌ Отсутствую"
		case domain.StatusIll:
			status = "🤒 Больничный"
		}
	}
	header := "📅 <b>Посещаемость на " + domain.FormatDisplayDate(date) + "</b>"
	if date == now.Format("2006-01-02") {
		header = "📅 <b>Посещаемость на сегодня (" + domain.FormatDisplayDate(date) + ")</b>"
	}
	text := fmt.Sprintf("%s\nСтудент: <b>%s</b>\nСтатус: <b>%s</b>\n\nВыбери статус:",
		header, html.EscapeString(st.FullName), status)

	rows := [][]telego.InlineKeyboardButton{
		row(b("✅ Весь день", "att|set|"+date+"|present")),
		row(b("🌗 Частично (выбрать пары)", "att|part|"+date)),
		row(b("❌ Отсутствую", "att|set|"+date+"|absent"), b("🤒 Больничный", "att|set|"+date+"|ill")),
	}
	if has && !st.IsIll {
		rows = append(rows, row(b("🔄 Сбросить отметку", "att|reset|"+date)))
	}
	rows = append(rows,
		row(b("🗓 Отметиться на другой день", "att|pickdate")),
		row(b("⬅️ В главное меню", "nav|main")),
	)
	return text, kb(rows...)
}

func (h *Handler) showAttendance(ctx context.Context, tgID int64, date string, edit func(string, *telego.InlineKeyboardMarkup) error) error {
	st, err := h.svc.StudentByTelegram(ctx, tgID)
	if err != nil {
		return err
	}
	att, has, err := h.svc.GetAttendance(ctx, st.ID, date)
	if err != nil {
		return err
	}
	text, markup := attendanceCard(st, date, att, has, h.now())
	return edit(text, markup)
}

func partialMenu(date string, selected map[int]bool) (string, *telego.InlineKeyboardMarkup) {
	sel := selectedCSV(selected)
	var rows [][]telego.InlineKeyboardButton
	for i := 1; i <= 6; i += 2 {
		var r []telego.InlineKeyboardButton
		for _, n := range []int{i, i + 1} {
			label := domain.PairTime(n)
			if selected[n] {
				label = "✅ " + label
			}
			data := fmt.Sprintf("att|partt|%s|%s|%d", date, sel, n)
			r = append(r, b(label, data))
		}
		rows = append(rows, r)
	}
	rows = append(rows, row(b("💾 Сохранить", fmt.Sprintf("att|parts|%s|%s", date, sel))))
	rows = append(rows, row(b("⬅️ Назад", "att|open|"+date)))
	text := "🌗 <b>Частичное присутствие (" + domain.FormatDisplayDate(date) + ")</b>\nОтметь пары, когда будешь на занятиях, и нажми «Сохранить»:"
	return text, kb(rows...)
}

func (h *Handler) showPartial(ctx context.Context, tgID int64, date string, selected map[int]bool, edit func(string, *telego.InlineKeyboardMarkup) error) error {
	if selected == nil {
		selected = map[int]bool{}
		st, err := h.svc.StudentByTelegram(ctx, tgID)
		if err != nil {
			return err
		}
		if att, has, err := h.svc.GetAttendance(ctx, st.ID, date); err == nil && has && att.Status == domain.StatusPartial {
			selected = parseSelected(att.AttendedPairs)
		}
	}
	text, markup := partialMenu(date, selected)
	return edit(text, markup)
}

func (h *Handler) showProfile(ctx context.Context, tgID int64, edit func(string, *telego.InlineKeyboardMarkup) error) error {
	st, err := h.svc.StudentByTelegram(ctx, tgID)
	if err != nil {
		return err
	}
	today := h.today()
	att, has, _ := h.svc.GetAttendance(ctx, st.ID, today)

	trust := "👤 Обычный режим\nОтмечайся на пары самостоятельно — каждый день или заранее на неделю."
	if st.IsTrusted {
		trust = "⭐ Надёжный студент\nЕсли утром не отметишься — бот засчитает присутствие автоматически."
	}
	status := "⚠️ Не отмечен на сегодня"
	if st.IsIll {
		status = "🤒 <b>На больничном</b>"
	} else if has {
		switch att.Status {
		case domain.StatusPresent:
			status = "✅ Буду весь день"
		case domain.StatusAbsent:
			status = "❌ Отсутствую"
		case domain.StatusIll:
			status = "🤒 На больничном"
		case domain.StatusPartial:
			status = "🕒 Буду на парах: " + domain.FormatPairsList(att.AttendedPairs)
		}
	} else if st.IsTrusted {
		status = "✅ Автоподтверждено"
	}

	illLabel := "🤒 Я на больничном"
	if st.IsIll {
		illLabel = "✅ Я выздоровел"
	}
	remindLabel := "🔔 Напоминалка: ВКЛ"
	if !st.RemindEnabled {
		remindLabel = "🔕 Напоминалка: ВЫКЛ"
	}

	text := fmt.Sprintf("👤 <b>Профиль: %s</b>\n\n%s\n\n📅 <b>Сегодня (%s):</b> %s",
		html.EscapeString(st.FullName), trust, h.now().Format("02.01"), status)
	markup := kb(
		row(b(illLabel, "prof|ill")),
		row(b(remindLabel, "prof|remind")),
		row(b("🔄 Обновить", "prof|refresh"), b("⬅️ В главное меню", "nav|main")),
	)
	return edit(text, markup)
}

func (h *Handler) cbProfile(ctx context.Context, tgID int64, action string, edit func(string, *telego.InlineKeyboardMarkup) error) error {
	st, err := h.svc.StudentByTelegram(ctx, tgID)
	if err != nil {
		return err
	}
	switch action {
	case "ill":
		if err := h.svc.SetIll(ctx, tgID, !st.IsIll, h.today()); err != nil {
			return err
		}
	case "remind":
		if err := h.svc.SetRemind(ctx, tgID, !st.RemindEnabled); err != nil {
			return err
		}
	case "refresh":
	}
	return h.showProfile(ctx, tgID, edit)
}

func (h *Handler) showQueuesList(ctx context.Context, tgID int64, edit func(string, *telego.InlineKeyboardMarkup) error) error {
	st, err := h.svc.StudentByTelegram(ctx, tgID)
	if err != nil {
		return err
	}
	queues, err := h.svc.ListQueues(ctx, st.GroupID, 10)
	if err != nil {
		return err
	}
	text := "📋 <b>Очереди на сдачу</b>\nВыбери очередь:"
	var rows [][]telego.InlineKeyboardButton
	for _, q := range queues {
		icon := "🔓"
		if !q.IsOpen && q.OpenAt != "" {
			icon = "⏳"
		} else if !q.IsOpen {
			icon = "🔒"
		}
		label := fmt.Sprintf("%s %s (%s)", icon, q.Title, domain.FormatDisplayDate(q.LessonDate))
		rows = append(rows, row(b(label, "q|view|"+strconv.FormatInt(q.ID, 10))))
	}
	if len(queues) == 0 {
		text = "📋 <b>Очереди на сдачу</b>\nПока нет очередей."
	}
	rows = append(rows, row(b("⬅️ В главное меню", "nav|main")))
	return edit(text, kb(rows...))
}

func (h *Handler) showGroupManagePanel(ctx context.Context, tgID int64, edit func(string, *telego.InlineKeyboardMarkup) error) error {
	st, err := h.svc.StudentByTelegram(ctx, tgID)
	if err != nil {
		return err
	}
	if !st.CanManage() {
		return domain.ErrUnauthorized
	}
	text, markup := groupManagePanel()
	return edit(text, markup)
}

func groupManagePanel() (string, *telego.InlineKeyboardMarkup) {
	return "⚙️ <b>Управление группой</b>\nВыбери действие:", kb(
		row(b("📊 Сводка на сегодня", "adm|summary"), b("🟢 Надёжные люди", "adm|trust")),
		row(b("⚙️ Управление очередями", "q|list"), b("🗓 График", "adm|schedule")),
		row(b("⬅️ В главное меню", "nav|main")),
	)
}

func (h *Handler) cbOwner(ctx context.Context, tgID int64, parts []string, edit func(string, *telego.InlineKeyboardMarkup) error, toast *string, alert *bool) error {
	if tgID != h.ownerID {
		return domain.ErrUnauthorized
	}
	switch parts[1] {
	case "panel":
		text, markup := ownerPanel()
		return edit(text, markup)
	case "back":
		hasAdmin := h.hasAdminGroup(ctx, tgID)
		text, markup := ownerRootPanel(hasAdmin)
		return edit(text, markup)
	case "groups":
		return h.cbOwnerGroups(ctx, tgID, edit)
	case "group":
		if len(parts) < 3 {
			return nil
		}
		return h.cbOwnerGroupCard(ctx, tgID, parts[2], edit)
	case "create":
		h.setState(tgID, "own_create_group")
		return edit("✍️ Введи название новой группы:", nil)
	case "invite":
		return h.cbOwnerInviteList(ctx, tgID, edit)
	case "delete":
		return h.cbOwnerDeleteList(ctx, tgID, edit)
	case "delete_yes":
		if len(parts) < 3 {
			return nil
		}
		id, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil {
			return err
		}
		if err := h.svc.DeleteGroup(ctx, id); err != nil {
			return err
		}
		*toast = "🗑 Группа удалена"
		return h.cbOwnerGroups(ctx, tgID, edit)
	case "delete_no":
		if len(parts) < 3 {
			return nil
		}
		return h.cbOwnerGroupCard(ctx, tgID, parts[2], edit)
	case "members":
		if len(parts) < 3 {
			return nil
		}
		return h.cbOwnerMembers(ctx, tgID, parts[2], edit)
	case "member":
		if len(parts) < 4 {
			return nil
		}
		return h.cbOwnerMemberCard(ctx, tgID, parts[2], parts[3], edit)
	case "member_set":
		if len(parts) < 5 {
			return nil
		}
		gid, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil {
			return err
		}
		sid, err := strconv.ParseInt(parts[3], 10, 64)
		if err != nil {
			return err
		}
		role := domain.Role(parts[4])
		if err := h.svc.SetRole(ctx, gid, tgID, sid, role); err != nil {
			return err
		}
		return h.cbOwnerMemberCard(ctx, tgID, parts[2], parts[3], edit)
	case "member_remove":
		if len(parts) < 4 {
			return nil
		}
		gid, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil {
			return err
		}
		sid, err := strconv.ParseInt(parts[3], 10, 64)
		if err != nil {
			return err
		}
		if !h.confirmOnce(tgID, "member_remove|"+parts[2]+"|"+parts[3]) {
			target, err := h.svc.StudentByID(ctx, sid)
			if err != nil {
				return err
			}
			return edit(fmt.Sprintf("🚫 Удалить <b>%s</b> из группы?\n\nДоступ к боту пропадёт, запись в очередях и посещаемость удалятся.\n\nНажми «Да, удалить» ещё раз в течение 5 сек.",
				html.EscapeString(target.FullName)), kb(
				row(b("🚫 Да, удалить", "own|member_remove|"+parts[2]+"|"+parts[3])),
				row(b("⬅️ Отмена", "own|member|"+parts[2]+"|"+parts[3])),
			))
		}
		if err := h.svc.RemoveStudent(ctx, gid, tgID, sid); err != nil {
			return err
		}
		return h.cbOwnerMembers(ctx, tgID, parts[2], edit)
	}
	return nil
}

func (h *Handler) cbOwnerGroups(ctx context.Context, tgID int64, edit func(string, *telego.InlineKeyboardMarkup) error) error {
	groups, err := h.svc.Groups(ctx)
	if err != nil {
		return err
	}
	if len(groups) == 0 {
		return edit("👥 Групп пока нет.", kb(row(b("➕ Создать группу", "own|create")), row(b("⬅️ В панель", "own|back"))))
	}
	var sb strings.Builder
	sb.WriteString("👥 <b>Группы:</b>\n\n")
	for i, g := range groups {
		sb.WriteString(fmt.Sprintf("%d. %s (id=%d)\n", i+1, html.EscapeString(g.Title), g.ID))
	}
	rows := [][]telego.InlineKeyboardButton{
		row(b("⬅️ В панель", "own|back")),
	}
	for _, g := range groups {
		rows = append(rows, row(b(fmt.Sprintf("⚙️ %s (id=%d)", g.Title, g.ID), "own|group|"+strconv.FormatInt(g.ID, 10))))
	}
	return edit(sb.String(), kb(rows...))
}

func (h *Handler) cbOwnerGroupCard(ctx context.Context, tgID int64, idStr string, edit func(string, *telego.InlineKeyboardMarkup) error) error {
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		return err
	}
	g, err := h.svc.Group(ctx, id)
	if err != nil {
		return err
	}
	text := fmt.Sprintf("👥 <b>%s</b> (id=%d)", html.EscapeString(g.Title), g.ID)
	markup := kb(
		row(b("👥 Участники", "own|members|"+idStr)),
		row(b("🎟 Инвайт старосте", "own|invite|"+idStr)),
		row(b("🗑 Удалить", "own|delete_confirm|"+idStr)),
		row(b("⬅️ К группам", "own|groups")),
	)
	return edit(text, markup)
}
func (h *Handler) cbOwnerInviteList(ctx context.Context, tgID int64, edit func(string, *telego.InlineKeyboardMarkup) error) error {
	groups, err := h.svc.Groups(ctx)
	if err != nil {
		return err
	}
	if len(groups) == 0 {
		return edit("Нет групп для инвайта.", kb(row(b("⬅️ В панель", "own|back"))))
	}
	var sb strings.Builder
	sb.WriteString("🎟 <b>Инвайт старосте</b>\nНапиши id группы:\n\n")
	for _, g := range groups {
		sb.WriteString(fmt.Sprintf("• %s — id=%d\n", html.EscapeString(g.Title), g.ID))
	}
	h.setState(tgID, "own_wait_invite_group")
	return edit(sb.String(), kb(row(b("⬅️ В панель", "own|back"))))
}

func (h *Handler) cbOwnerDeleteList(ctx context.Context, tgID int64, edit func(string, *telego.InlineKeyboardMarkup) error) error {
	groups, err := h.svc.Groups(ctx)
	if err != nil {
		return err
	}
	if len(groups) == 0 {
		return edit("Нет групп для удаления.", kb(row(b("⬅️ В панель", "own|back"))))
	}
	var sb strings.Builder
	sb.WriteString("🗑 <b>Удалить группу</b>\nНапиши id группы:\n\n")
	for _, g := range groups {
		sb.WriteString(fmt.Sprintf("• %s — id=%d\n", html.EscapeString(g.Title), g.ID))
	}
	h.setState(tgID, "own_wait_delete_group")
	return edit(sb.String(), kb(row(b("⬅️ В панель", "own|back"))))
}

func ownerPanel() (string, *telego.InlineKeyboardMarkup) {
	return "👑 <b>Панель владельца</b>\nВыбери действие:", kb(
		row(b("👥 Группы", "own|groups"), b("➕ Создать группу", "own|create")),
		row(b("⬅️ В панель", "own|back")),
	)
}

func (h *Handler) cbAdmin(ctx context.Context, tgID int64, parts []string, edit func(string, *telego.InlineKeyboardMarkup) error) error {
	st, err := h.svc.StudentByTelegram(ctx, tgID)
	if err != nil {
		return err
	}
	if !st.CanManage() {
		return domain.ErrUnauthorized
	}
	switch parts[1] {
	case "summary":
		rows, err := h.svc.Summary(ctx, st.GroupID, tgID, h.today())
		if err != nil {
			return err
		}
		return edit(renderSummary(rows, h.today(), h.now()), kb(row(b("⬅️ Назад", "nav|manage"))))
	case "trust":
		return h.showTrusted(ctx, tgID, edit)
	case "trust_t":
		if len(parts) < 3 {
			return nil
		}
		id, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil {
			return err
		}
		target, err := h.svc.StudentByID(ctx, id)
		if err != nil {
			return err
		}
		if err := h.svc.SetTrusted(ctx, st.GroupID, tgID, id, !target.IsTrusted); err != nil {
			return err
		}
		return h.showTrusted(ctx, tgID, edit)
	case "setup":
		if tgID == h.ownerID {
			text, markup := adminSetupPanel("own|back")
			return edit(text, markup)
		}
		return nil
	case "schedule":
		return h.showSchedule(ctx, tgID, edit)
	case "toggle_day":
		if len(parts) < 3 {
			return nil
		}
		day := parts[2]
		weekdays, _ := h.svc.Setting(ctx, st.GroupID, "study_weekdays")
		if weekdays == "" {
			weekdays = "1,2,3,4,5,6"
		}
		active := map[string]bool{}
		for _, d := range strings.Split(weekdays, ",") {
			if d = strings.TrimSpace(d); d != "" {
				active[d] = true
			}
		}
		if active[day] {
			delete(active, day)
		} else {
			active[day] = true
		}
		var out []string
		for _, d := range []string{"1", "2", "3", "4", "5", "6", "0"} {
			if active[d] {
				out = append(out, d)
			}
		}
		if err := h.svc.SetSetting(ctx, st.GroupID, "study_weekdays", strings.Join(out, ",")); err != nil {
			return err
		}
		return h.showSchedule(ctx, tgID, edit)
	case "toggle_vacation":
		cur, _ := h.svc.Setting(ctx, st.GroupID, "vacation_mode")
		next := "1"
		if cur == "1" {
			next = "0"
		}
		if err := h.svc.SetSetting(ctx, st.GroupID, "vacation_mode", next); err != nil {
			return err
		}
		return h.showSchedule(ctx, tgID, edit)
	case "rename":
		return h.cbRenameList(ctx, tgID, edit)
	case "rename_pick":
		if len(parts) < 3 {
			return nil
		}
		id, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil {
			return err
		}
		h.setState(tgID, fmt.Sprintf("rename_wait_name|%d", id))
		return edit("✍️ Введи новое ФИО для студента:", nil)
	case "invite_students":
		return h.cbInviteStudents(ctx, tgID)
	case "roles":
		return h.cbAdminRoles(ctx, tgID, edit)
	case "role_pick":
		if len(parts) < 3 {
			return nil
		}
		id, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil {
			return err
		}
		return h.cbAdminRolePick(ctx, tgID, id, edit)
	case "role_set":
		if len(parts) < 4 {
			return nil
		}
		id, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil {
			return err
		}
		role := domain.Role(parts[3])
		if err := h.svc.SetRole(ctx, st.GroupID, tgID, id, role); err != nil {
			return err
		}
		return h.cbAdminRoles(ctx, tgID, edit)
	case "remove":
		if len(parts) < 3 {
			return nil
		}
		id, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil {
			return err
		}
		if !h.confirmOnce(tgID, "remove|"+parts[2]) {
			target, err := h.svc.StudentByID(ctx, id)
			if err != nil {
				return err
			}
			return edit(fmt.Sprintf("🚫 Удалить <b>%s</b> из группы?\n\nДоступ к боту пропадёт, запись в очередях и посещаемость удалятся.\n\nНажми «Да, удалить» ещё раз в течение 5 сек.",
				html.EscapeString(target.FullName)), kb(
				row(b("🚫 Да, удалить", "adm|remove|"+parts[2])),
				row(b("⬅️ Отмена", "adm|role_pick|"+parts[2])),
			))
		}
		if err := h.svc.RemoveStudent(ctx, st.GroupID, tgID, id); err != nil {
			return err
		}
		return h.cbAdminRoles(ctx, tgID, edit)
	}
	return nil
}

func (h *Handler) showTrusted(ctx context.Context, tgID int64, edit func(string, *telego.InlineKeyboardMarkup) error) error {
	st, err := h.svc.StudentByTelegram(ctx, tgID)
	if err != nil {
		return err
	}
	students, err := h.svc.StudentsByGroup(ctx, st.GroupID)
	if err != nil {
		return err
	}
	var rows [][]telego.InlineKeyboardButton
	for _, s := range students {
		label := "⚪ " + s.FullName
		if s.IsTrusted {
			label = "🟢 " + s.FullName
		}
		rows = append(rows, row(b(label, "adm|trust_t|"+strconv.FormatInt(s.ID, 10))))
	}
	rows = append(rows, row(b("⬅️ Назад", "nav|manage")))
	return edit("🟢 <b>Надёжные люди</b>\nНажми на фамилию, чтобы переключить:", kb(rows...))
}

func (h *Handler) showSchedule(ctx context.Context, tgID int64, edit func(string, *telego.InlineKeyboardMarkup) error) error {
	st, err := h.svc.StudentByTelegram(ctx, tgID)
	if err != nil {
		return err
	}
	if !st.CanManage() {
		return domain.ErrUnauthorized
	}

	weekdays, _ := h.svc.Setting(ctx, st.GroupID, "study_weekdays")
	if weekdays == "" {
		weekdays = "1,2,3,4,5,6"
	}
	active := map[string]bool{}
	for _, d := range strings.Split(weekdays, ",") {
		active[strings.TrimSpace(d)] = true
	}

	dayBtn := func(code, name string) telego.InlineKeyboardButton {
		icon := "❌ "
		if active[code] {
			icon = "✅ "
		}
		return b(icon+name, "adm|toggle_day|"+code)
	}

	vacation, _ := h.svc.Setting(ctx, st.GroupID, "vacation_mode")
	vacLabel := "🏖 Каникулы / Сессия: ВЫКЛ"
	if vacation == "1" {
		vacLabel = "🏖 Каникулы / Сессия: ВКЛ (рассылка на паузе)"
	}

	markup := kb(
		row(dayBtn("1", "Пн"), dayBtn("2", "Вт"), dayBtn("3", "Ср"), dayBtn("4", "Чт")),
		row(dayBtn("5", "Пт"), dayBtn("6", "Сб"), dayBtn("0", "Вс")),
		row(b(vacLabel, "adm|toggle_vacation")),
		row(b("⬅️ Назад", "nav|manage")),
	)
	text := "🗓 <b>График учёбы и рассылки</b>\n\n" +
		"• Выбери учебные дни недели — в дни с ❌ утренняя рассылка не приходит.\n" +
		"• <b>Каникулы / Сессия:</b> пауза утренних уведомлений для всей группы."
	return edit(text, markup)
}

func renderSummary(rows []application.SummaryRow, date string, now time.Time) string {
	var sb strings.Builder
	sb.WriteString("📊 <b>Сводка на " + domain.FormatDisplayDate(date) + "</b>\n\n")
	present := 0
	for i, r := range rows {
		icon := "⏳"
		if r.Student.IsIll {
			icon = "🤒"
		} else if !r.HasAttendance {
			if r.Student.IsTrusted {
				icon = "✅"
			}
		} else {
			switch r.Attendance.Status {
			case domain.StatusPresent:
				icon = "✅"
			case domain.StatusPartial:
				icon = "🌗"
			case domain.StatusAbsent:
				icon = "❌"
			case domain.StatusIll:
				icon = "🤒"
			}
		}
		extra := ""
		if r.HasAttendance && r.Attendance.Status == domain.StatusPartial {
			extra = " (" + domain.FormatPairsList(r.Attendance.AttendedPairs) + ")"
		}
		badge := ""
		if r.HasAttendance && r.Attendance.MarkedBy == domain.MarkedSelf && !r.Attendance.UpdatedAt.IsZero() {
			if el := domain.FormatElapsed(r.Attendance.UpdatedAt, now); el != "" {
				badge = " <code>✍️ " + el + "</code>"
			} else {
				badge = " <code>✍️</code>"
			}
		}
		sb.WriteString(fmt.Sprintf("%d. %s <a href=\"tg://user?id=%d\">%s</a>%s%s\n",
			i+1, icon, r.Student.TelegramID, html.EscapeString(r.Student.FullName), badge, extra))
		if r.Present {
			present++
		}
	}
	sb.WriteString(fmt.Sprintf("\nИтого на парах: <b>%d из %d</b>", present, len(rows)))
	return sb.String()
}

func (h *Handler) cbQueue(
	ctx context.Context,
	tgID, chatID int64,
	chatType string,
	parts []string,
	edit func(string, *telego.InlineKeyboardMarkup) error,
	toast *string,
	alert *bool,
) error {
	action := parts[1]
	isPrivate := chatType == telego.ChatTypePrivate

	switch action {
	case "view":
		if len(parts) < 3 {
			return nil
		}
		id, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil {
			return err
		}
		view, err := h.svc.QueueView(ctx, id)
		if err != nil {
			return err
		}
		text := renderQueue(view)
		markup := queueStudentKeyboard(view.Queue)
		return edit(text, markup)
	case "join", "leave", "skip":
		if len(parts) < 3 {
			return nil
		}
		id, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil {
			return err
		}
		var resErr error
		switch action {
		case "join":
			pos, err := h.svc.JoinQueue(ctx, id, tgID)
			if err == nil {
				*toast = fmt.Sprintf("✅ Ты в очереди, место #%d", pos)
			}
			resErr = err
		case "leave":
			pos, _ := h.svc.QueuePosition(ctx, id, tgID)
			if pos == 0 {
				*toast = "Сначала встань в очередь"
				*alert = true
				return nil
			}
			if !h.confirmOnce(tgID, "leave|"+parts[2]) {
				*toast = "Нажми «Выйти» ещё раз за 5 сек"
				*alert = true
				return nil
			}
			removed, err := h.svc.LeaveQueue(ctx, id, tgID)
			if err == nil {
				if removed {
					*toast = "Ты вышел из очереди"
				} else {
					*toast = "Тебя нет в очереди"
				}
			}
			resErr = err
		case "skip":
			pos, _ := h.svc.QueuePosition(ctx, id, tgID)
			if pos == 0 {
				*toast = "Сначала встань в очередь"
				*alert = true
				return nil
			}
			if !h.confirmOnce(tgID, "skip|"+parts[2]) {
				*toast = "Нажми «Пропустить» ещё раз за 5 сек"
				*alert = true
				return nil
			}
			newPos, err := h.svc.SkipQueue(ctx, id, tgID)
			if err == nil {
				*toast = fmt.Sprintf("⏬ Ты пропустил место, теперь #%d", newPos)
			}
			resErr = err
		}
		if resErr != nil {
			return resErr
		}
		if isPrivate {
			view, err := h.svc.QueueView(ctx, id)
			if err == nil {
				return edit(renderQueue(view), queueStudentKeyboard(view.Queue))
			}
		}
		return nil
	case "list":
		return h.showAdminQueues(ctx, tgID, edit)
	case "manage":
		if len(parts) < 3 {
			return nil
		}
		return h.showManageQueue(ctx, tgID, parts[2], edit)
	case "toggle":
		if len(parts) < 3 {
			return nil
		}
		id, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil {
			return err
		}
		if _, err := h.svc.ToggleQueue(ctx, id, tgID); err != nil {
			return err
		}
		*toast = "Статус изменён"
		return h.showManageQueue(ctx, tgID, parts[2], edit)
	case "delete":
		if len(parts) < 3 {
			return nil
		}
		if !h.confirmOnce(tgID, "delete|"+parts[2]) {
			*toast = "Нажми «Удалить» ещё раз за 5 сек"
			*alert = true
			return nil
		}
		id, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil {
			return err
		}
		if err := h.svc.DeleteQueue(ctx, id, tgID); err != nil {
			return err
		}
		*toast = "🗑 Очередь удалена"
		return h.showAdminQueues(ctx, tgID, edit)
	case "refresh":
		if len(parts) < 3 {
			return nil
		}
		return h.showManageQueue(ctx, tgID, parts[2], edit)
	case "new":
		return h.cbQueueNewDates(ctx, tgID, edit)
	case "new_date":
		if len(parts) < 3 {
			return nil
		}
		return h.cbQueueNewPairs(ctx, tgID, parts[2], edit)
	case "new_pair":
		if len(parts) < 4 {
			return nil
		}
		return h.cbQueueNewOpen(ctx, tgID, parts[2], parts[3], edit)
	case "new_open":
		if len(parts) < 5 {
			return nil
		}
		return h.cbQueueNewStart(ctx, tgID, parts[2], parts[3], parts[4], edit)
	}
	return nil
}

func queueStudentKeyboard(q domain.Queue) *telego.InlineKeyboardMarkup {
	id := strconv.FormatInt(q.ID, 10)
	rows := [][]telego.InlineKeyboardButton{}
	if q.IsOpen {
		rows = append(rows,
			row(b("➕ Встать в очередь", "q|join|"+id), b("❌ Выйти", "q|leave|"+id)),
			row(b("⏬ Пропустить место", "q|skip|"+id)),
		)
	}
	rows = append(rows, row(b("⬅️ К списку очередей", "nav|queues")))
	return kb(rows...)
}

func (h *Handler) showAdminQueues(ctx context.Context, tgID int64, edit func(string, *telego.InlineKeyboardMarkup) error) error {
	st, err := h.svc.StudentByTelegram(ctx, tgID)
	if err != nil {
		return err
	}
	if !st.CanManage() {
		return domain.ErrUnauthorized
	}
	queues, err := h.svc.ListQueues(ctx, st.GroupID, 10)
	if err != nil {
		return err
	}
	text := "⚙️ <b>Управление очередями</b>\nВыбери очередь:"
	var rows [][]telego.InlineKeyboardButton
	for _, q := range queues {
		icon := "🔓"
		if !q.IsOpen && q.OpenAt != "" {
			icon = "⏳"
		} else if !q.IsOpen {
			icon = "🔒"
		}
		label := fmt.Sprintf("%s %s (%s)", icon, q.Title, domain.FormatDisplayDate(q.LessonDate))
		rows = append(rows, row(b(label, "q|manage|"+strconv.FormatInt(q.ID, 10))))
	}
	if len(queues) == 0 {
		text = "⚙️ <b>Управление очередями</b>\nОчередей нет."
	}
	rows = append(rows,
		row(b("➕ Создать очередь", "q|new")),
		row(b("⬅️ Назад", "nav|manage")),
	)
	return edit(text, kb(rows...))
}

func (h *Handler) showManageQueue(ctx context.Context, tgID int64, idStr string, edit func(string, *telego.InlineKeyboardMarkup) error) error {
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		return err
	}
	view, err := h.svc.QueueView(ctx, id)
	if err != nil {
		return err
	}
	q := view.Queue
	text := renderQueue(view)
	toggleLabel := "🔒 Закрыть запись"
	if !q.IsOpen {
		toggleLabel = "🔓 Открыть запись"
	}
	markup := kb(
		row(b(toggleLabel, "q|toggle|"+idStr), b("🔄 Обновить", "q|refresh|"+idStr)),
		row(b("🗑 Удалить очередь", "q|delete|"+idStr)),
		row(b("⬅️ К списку", "q|list")),
	)
	return edit(text, markup)
}

func (h *Handler) cbQueueNewDates(ctx context.Context, tgID int64, edit func(string, *telego.InlineKeyboardMarkup) error) error {
	st, err := h.svc.StudentByTelegram(ctx, tgID)
	if err != nil {
		return err
	}
	if !st.CanManage() {
		return domain.ErrUnauthorized
	}
	now := h.now()
	var rows [][]telego.InlineKeyboardButton
	for i := 0; i < 6; i++ {
		d := now.AddDate(0, 0, i)
		rows = append(rows, row(b(d.Format("02.01.2006"), "q|new_date|"+d.Format("2006-01-02"))))
	}
	rows = append(rows, row(b("⬅️ Отмена", "nav|manage")))
	return edit("📅 <b>Создание очереди (1/4)</b>\nВыбери дату пары:", kb(rows...))
}

func (h *Handler) cbQueueNewPairs(ctx context.Context, tgID int64, date string, edit func(string, *telego.InlineKeyboardMarkup) error) error {
	var rows [][]telego.InlineKeyboardButton
	for i := 1; i <= 6; i += 2 {
		n1, n2 := i, i+1
		rows = append(rows, row(
			b(domain.PairTime(n1), fmt.Sprintf("q|new_pair|%s|%d", date, n1)),
			b(domain.PairTime(n2), fmt.Sprintf("q|new_pair|%s|%d", date, n2)),
		))
	}
	rows = append(rows, row(b("⬅️ Отмена", "nav|manage")))
	return edit("⏰ <b>Создание очереди (2/4)</b>\nВыбери пару:", kb(rows...))
}

func (h *Handler) cbQueueNewOpen(ctx context.Context, tgID int64, date, pair string, edit func(string, *telego.InlineKeyboardMarkup) error) error {
	now := h.now()
	today := now.Format("2006-01-02")
	var rows [][]telego.InlineKeyboardButton
	rows = append(rows, row(b("🚀 Открыть сразу", fmt.Sprintf("q|new_open|%s|%s|now", date, pair))))
	var timeBtns []telego.InlineKeyboardButton
	for _, hm := range []string{"19:00", "20:00", "21:00"} {
		if today == date {
			hh, mm := parseHM(hm)
			if hh*60+mm <= now.Hour()*60+now.Minute() {
				continue
			}
		}
		timeBtns = append(timeBtns, b("⏰ В "+hm, fmt.Sprintf("q|new_open|%s|%s|%s", date, pair, hm)))
	}
	for i := 0; i < len(timeBtns); i += 2 {
		if i+1 < len(timeBtns) {
			rows = append(rows, row(timeBtns[i], timeBtns[i+1]))
		} else {
			rows = append(rows, row(timeBtns[i]))
		}
	}
	rows = append(rows, row(b("⬅️ Отмена", "nav|manage")))
	return edit("⏳ <b>Создание очереди (3/4)</b>\nКогда открыть запись?", kb(rows...))
}

func parseHM(s string) (int, int) {
	var hh, mm int
	fmt.Sscanf(s, "%d:%d", &hh, &mm)
	return hh, mm
}

func (h *Handler) cbQueueNewStart(ctx context.Context, tgID int64, date, pairStr, mode string, edit func(string, *telego.InlineKeyboardMarkup) error) error {
	st, err := h.svc.StudentByTelegram(ctx, tgID)
	if err != nil {
		return err
	}
	if !st.CanManage() {
		return domain.ErrUnauthorized
	}
	openAt := ""
	if mode != "now" {
		today := h.now().Format("2006-01-02")
		openAt = today + " " + mode
		parsed, err := time.ParseInLocation("2006-01-02 15:04", openAt, domain.MSK())
		if err != nil || !parsed.After(h.now()) {
			return fmt.Errorf("это время уже прошло")
		}
	}
	meta := fmt.Sprintf("queue|%d|%s|%s|%s", st.GroupID, date, pairStr, openAt)
	h.setState(tgID, meta)
	return edit("✍️ <b>Создание очереди (4/4)</b>\nОтправь название очереди сообщением (например: <code>АиСД защита практики</code>):", nil)
}

func (h *Handler) handleQueueTitle(ctx context.Context, chatID, tgID int64, meta, title string) error {
	parts := strings.Split(meta, "|")
	// queue|groupID|date|pair|openAt
	if len(parts) < 5 {
		h.setState(tgID, "")
		return nil
	}
	groupID, _ := strconv.ParseInt(parts[1], 10, 64)
	date := parts[2]
	pair, _ := strconv.Atoi(parts[3])
	openAt := parts[4]
	if len([]rune(strings.TrimSpace(title))) < 2 {
		return h.reply(ctx, chatID, "Название слишком короткое, отправь ещё раз:")
	}
	q, err := h.svc.CreateQueue(ctx, application.CreateQueueInput{
		GroupID: groupID, ActorTG: tgID, Title: title,
		LessonDate: date, PairNumber: pair, OpenAt: openAt,
	})
	if err != nil {
		h.setState(tgID, "")
		return h.reply(ctx, chatID, errorText(err))
	}
	h.setState(tgID, "")
	return h.reply(ctx, chatID, fmt.Sprintf("✅ Очередь <b>%s</b> создана (id=%d).", html.EscapeString(q.Title), q.ID))
}

func (h *Handler) cbRenameList(ctx context.Context, tgID int64, edit func(string, *telego.InlineKeyboardMarkup) error) error {
	st, err := h.svc.StudentByTelegram(ctx, tgID)
	if err != nil {
		return err
	}
	students, err := h.svc.StudentsByGroup(ctx, st.GroupID)
	if err != nil {
		return err
	}
	if len(students) == 0 {
		return edit("В группе пока нет студентов.", kb(row(b("⬅️ Назад", "adm|setup"))))
	}
	var sb strings.Builder
	sb.WriteString("✏️ <b>Изменить ФИО</b>\nНажми на студента:\n\n")
	var rows [][]telego.InlineKeyboardButton
	for i, s := range students {
		handle := ""
		if s.Username != "" {
			handle = " (@" + s.Username + ")"
		}
		sb.WriteString(fmt.Sprintf("%d. %s%s\n", i+1, html.EscapeString(s.FullName), handle))
		rows = append(rows, row(b(fmt.Sprintf("%d. %s", i+1, s.FullName), "adm|rename_pick|"+strconv.FormatInt(s.ID, 10))))
	}
	rows = append(rows, row(b("⬅️ Назад", "adm|setup")))
	return edit(sb.String(), kb(rows...))
}

func (h *Handler) cbInviteStudents(ctx context.Context, tgID int64) error {
	st, err := h.svc.StudentByTelegram(ctx, tgID)
	if err != nil {
		return err
	}
	groupTitle := ""
	if g, err := h.svc.Group(ctx, st.GroupID); err == nil {
		groupTitle = g.Title
	}
	inv, err := h.svc.CreateInvite(ctx, application.CreateInviteInput{
		GroupID: st.GroupID, ActorTelegramID: tgID,
		Role: domain.RoleStudent, MaxUses: 50, TTL: 7 * 24 * time.Hour,
	})
	if err != nil {
		return err
	}
	text := fmt.Sprintf(
		"🎟 <b>Инвайт для студентов группы «%s»</b>\n\nОтправь боту @%s:\n\n<code>/join %s</code>\n\nДо 50 человек, действует 7 дней.",
		html.EscapeString(groupTitle), h.botUsername, inv.Code,
	)
	_, err = h.send(context.Background(), st.TelegramID, 0, text, nil)
	return err
}

func (h *Handler) handleRenameName(ctx context.Context, chatID, tgID int64, state, text string) error {
	parts := strings.SplitN(state, "|", 2)
	if len(parts) < 2 {
		h.setState(tgID, "")
		return nil
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		h.setState(tgID, "")
		return nil
	}
	name := strings.TrimSpace(text)
	if len([]rune(name)) < 2 {
		return h.reply(ctx, chatID, "Слишком короткое ФИО. Введи ещё раз:")
	}
	if err := h.svc.RenameStudent(ctx, id, name); err != nil {
		h.setState(tgID, "")
		return h.reply(ctx, chatID, errorText(err))
	}
	h.setState(tgID, "")
	return h.reply(ctx, chatID, fmt.Sprintf("✅ ФИО изменено на <b>%s</b>.", html.EscapeString(name)))
}

func roleIcon(r domain.Role) string {
	switch r {
	case domain.RoleAdmin:
		return "👑"
	case domain.RoleDeputy:
		return "🛡️"
	default:
		return "👤"
	}
}

func roleLabel(r domain.Role) string {
	switch r {
	case domain.RoleAdmin:
		return "Староста"
	case domain.RoleDeputy:
		return "Зам"
	default:
		return "Студент"
	}
}

func (h *Handler) cbAdminRoles(ctx context.Context, tgID int64, edit func(string, *telego.InlineKeyboardMarkup) error) error {
	st, err := h.svc.StudentByTelegram(ctx, tgID)
	if err != nil {
		return err
	}
	if !st.IsAdmin() {
		return domain.ErrUnauthorized
	}
	students, err := h.svc.StudentsByGroup(ctx, st.GroupID)
	if err != nil {
		return err
	}
	var rows [][]telego.InlineKeyboardButton
	for _, s := range students {
		label := fmt.Sprintf("%s %s", roleIcon(s.Role), s.FullName)
		rows = append(rows, row(b(label, "adm|role_pick|"+strconv.FormatInt(s.ID, 10))))
	}
	rows = append(rows, row(b("⬅️ Назад", "adm|setup")))
	return edit("🎭 <b>Назначить роль</b>\nВыбери студента:", kb(rows...))
}

func (h *Handler) cbAdminRolePick(ctx context.Context, tgID, studentID int64, edit func(string, *telego.InlineKeyboardMarkup) error) error {
	st, err := h.svc.StudentByTelegram(ctx, tgID)
	if err != nil {
		return err
	}
	if !st.IsAdmin() {
		return domain.ErrUnauthorized
	}
	target, err := h.svc.StudentByID(ctx, studentID)
	if err != nil {
		return err
	}
	if target.GroupID != st.GroupID {
		return domain.ErrStudentNotFound
	}
	text := fmt.Sprintf("🎭 <b>%s</b> (%s)\nВыбери роль:", html.EscapeString(target.FullName), roleLabel(target.Role))
	rows := [][]telego.InlineKeyboardButton{}
	if target.Role != domain.RoleDeputy {
		rows = append(rows, row(b("🛡️ Сделать замом", "adm|role_set|"+strconv.FormatInt(target.ID, 10)+"|deputy")))
	}
	if target.Role != domain.RoleStudent {
		rows = append(rows, row(b("👤 Сделать студентом", "adm|role_set|"+strconv.FormatInt(target.ID, 10)+"|student")))
	}
	if target.Role != domain.RoleAdmin && target.TelegramID != tgID {
		rows = append(rows, row(b("🚫 Удалить из группы", "adm|remove|"+strconv.FormatInt(target.ID, 10))))
	}
	rows = append(rows, row(b("⬅️ Назад", "adm|roles")))
	return edit(text, kb(rows...))
}

func (h *Handler) cbOwnerMembers(ctx context.Context, tgID int64, idStr string, edit func(string, *telego.InlineKeyboardMarkup) error) error {
	if tgID != h.ownerID {
		return domain.ErrUnauthorized
	}
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		return err
	}
	g, err := h.svc.Group(ctx, id)
	if err != nil {
		return err
	}
	students, err := h.svc.StudentsByGroup(ctx, id)
	if err != nil {
		return err
	}
	var rows [][]telego.InlineKeyboardButton
	for _, s := range students {
		label := fmt.Sprintf("%s %s", roleIcon(s.Role), s.FullName)
		rows = append(rows, row(b(label, "own|member|"+idStr+"|"+strconv.FormatInt(s.ID, 10))))
	}
	rows = append(rows, row(b("⬅️ К группе", "own|group|"+idStr)))
	text := fmt.Sprintf("👥 <b>Участники группы «%s»</b>\nНажми на студента, чтобы изменить роль:", html.EscapeString(g.Title))
	return edit(text, kb(rows...))
}

func (h *Handler) cbOwnerMemberCard(ctx context.Context, tgID int64, gidStr, sidStr string, edit func(string, *telego.InlineKeyboardMarkup) error) error {
	if tgID != h.ownerID {
		return domain.ErrUnauthorized
	}
	sid, err := strconv.ParseInt(sidStr, 10, 64)
	if err != nil {
		return err
	}
	target, err := h.svc.StudentByID(ctx, sid)
	if err != nil {
		return err
	}
	text := fmt.Sprintf("👤 <b>%s</b>\nТекущая роль: %s %s\n\nВыбери новую роль:",
		html.EscapeString(target.FullName), roleIcon(target.Role), roleLabel(target.Role))
	rows := [][]telego.InlineKeyboardButton{}
	if target.Role != domain.RoleAdmin {
		rows = append(rows, row(b("👑 Сделать старостой", "own|member_set|"+gidStr+"|"+sidStr+"|admin")))
	}
	if target.Role != domain.RoleDeputy {
		rows = append(rows, row(b("🛡️ Сделать замом", "own|member_set|"+gidStr+"|"+sidStr+"|deputy")))
	}
	if target.Role != domain.RoleStudent {
		rows = append(rows, row(b("👤 Сделать студентом", "own|member_set|"+gidStr+"|"+sidStr+"|student")))
	}
	if target.TelegramID != tgID {
		rows = append(rows, row(b("🚫 Удалить из группы", "own|member_remove|"+gidStr+"|"+sidStr)))
	}
	rows = append(rows, row(b("⬅️ К участникам", "own|members|"+gidStr)))
	return edit(text, kb(rows...))
}
