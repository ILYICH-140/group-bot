package handlers

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"group-bot/internal/config"
	"group-bot/internal/database"

	tele "gopkg.in/telebot.v3"
)

type mockContext struct {
	tele.Context

	bot        *tele.Bot
	sender     *tele.User
	chat       *tele.Chat
	message    *tele.Message
	callback   *tele.Callback
	text       string
	sent       []string
	edited     []string
	sentOpts   [][]interface{}
	editedOpts [][]interface{}
	responded  []*tele.CallbackResponse
	sendErr    error
	editErr    error
}

func (m *mockContext) Bot() *tele.Bot           { return m.bot }
func (m *mockContext) Sender() *tele.User       { return m.sender }
func (m *mockContext) Chat() *tele.Chat         { return m.chat }
func (m *mockContext) Message() *tele.Message   { return m.message }
func (m *mockContext) Callback() *tele.Callback { return m.callback }
func (m *mockContext) Text() string             { return m.text }

func (m *mockContext) Send(what interface{}, opts ...interface{}) error {
	if m.sendErr != nil {
		return m.sendErr
	}
	m.sent = append(m.sent, fmt.Sprint(what))
	m.sentOpts = append(m.sentOpts, opts)
	return nil
}

func (m *mockContext) Edit(what interface{}, opts ...interface{}) error {
	if m.editErr != nil {
		return m.editErr
	}
	m.edited = append(m.edited, fmt.Sprint(what))
	m.editedOpts = append(m.editedOpts, opts)
	return nil
}

func (m *mockContext) Respond(resp *tele.CallbackResponse) error {
	m.responded = append(m.responded, resp)
	return nil
}

func newMockPrivate(senderID int64) *mockContext {
	chat := &tele.Chat{ID: senderID, Type: tele.ChatPrivate}
	user := &tele.User{ID: senderID, FirstName: "Test", LastName: "User"}
	return &mockContext{
		sender:  user,
		chat:    chat,
		message: &tele.Message{ID: 1, Chat: chat, Sender: user},
	}
}

func newMockCallback(senderID int64, chatType, unique, data string) *mockContext {
	chat := &tele.Chat{ID: senderID, Type: chatType}
	user := &tele.User{ID: senderID, FirstName: "Test", LastName: "User"}
	m := &mockContext{
		sender:  user,
		chat:    chat,
		message: &tele.Message{ID: 1, Chat: chat, Sender: user},
	}
	if unique != "" || data != "" {
		m.callback = &tele.Callback{Unique: unique, Data: data}
	}
	return m
}

func newTestHandler(t *testing.T, students []config.SeedStudent, allowGuests bool) (*BotHandler, *sql.DB) {
	t.Helper()
	db, err := database.InitDB(config.DBConfig{LocalPath: ":memory:"})
	if err != nil {
		t.Fatalf("InitDB: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if err := database.SeedStudents(db, students, 1, 0); err != nil {
		t.Fatalf("SeedStudents: %v", err)
	}
	h := NewBotHandler(db, 1, allowGuests)
	return h, db
}

func defaultStudents() []config.SeedStudent {
	return []config.SeedStudent{
		{Name: "Админ Админович", ID: 1},
		{Name: "Иванов Иван", ID: 2},
		{Name: "Петров Пётр", ID: 3},
	}
}

func lastSent(m *mockContext) string {
	if len(m.sent) == 0 {
		return ""
	}
	return m.sent[len(m.sent)-1]
}

func lastEdited(m *mockContext) string {
	if len(m.edited) == 0 {
		return ""
	}
	return m.edited[len(m.edited)-1]
}

func lastRespond(m *mockContext) string {
	if len(m.responded) == 0 {
		return ""
	}
	r := m.responded[len(m.responded)-1]
	if r == nil {
		return ""
	}
	return r.Text
}

func markupTexts(opts []interface{}) []string {
	var out []string
	for _, opt := range opts {
		rm, ok := opt.(*tele.ReplyMarkup)
		if !ok || rm == nil {
			continue
		}
		for _, row := range rm.InlineKeyboard {
			for _, btn := range row {
				out = append(out, btn.Text)
			}
		}
		for _, row := range rm.ReplyKeyboard {
			for _, btn := range row {
				out = append(out, btn.Text)
			}
		}
	}
	return out
}

func lastSentButtons(m *mockContext) []string {
	if len(m.sentOpts) == 0 {
		return nil
	}
	return markupTexts(m.sentOpts[len(m.sentOpts)-1])
}

func lastEditedButtons(m *mockContext) []string {
	if len(m.editedOpts) == 0 {
		return nil
	}
	return markupTexts(m.editedOpts[len(m.editedOpts)-1])
}

func mustContain(t *testing.T, s, sub string) {
	t.Helper()
	if !strings.Contains(s, sub) {
		t.Fatalf("expected %q to contain %q", s, sub)
	}
}

func mustNotContain(t *testing.T, s, sub string) {
	t.Helper()
	if strings.Contains(s, sub) {
		t.Fatalf("expected %q NOT to contain %q", s, sub)
	}
}

func mustContainButton(t *testing.T, buttons []string, sub string) {
	t.Helper()
	for _, b := range buttons {
		if strings.Contains(b, sub) {
			return
		}
	}
	t.Fatalf("expected buttons %v to contain %q", buttons, sub)
}

func mustNotContainButton(t *testing.T, buttons []string, sub string) {
	t.Helper()
	for _, b := range buttons {
		if strings.Contains(b, sub) {
			t.Fatalf("expected buttons %v NOT to contain %q", buttons, sub)
		}
	}
}
