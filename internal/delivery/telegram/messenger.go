package telegram

import (
	"context"
	"strings"

	"github.com/mymmrac/telego"

	"group-bot/internal/application"
	"group-bot/internal/domain"
)

type Messenger struct {
	bot *telego.Bot
}

func NewMessenger(bot *telego.Bot) *Messenger { return &Messenger{bot: bot} }

func (m *Messenger) PublishQueue(ctx context.Context, view application.QueueView) (int, error) {
	q := view.Queue
	msg, err := m.bot.SendMessage(ctx, &telego.SendMessageParams{
		ChatID:          telego.ChatID{ID: q.ChatID},
		MessageThreadID: q.TopicID,
		Text:            renderQueue(view),
		ParseMode:       telego.ModeHTML,
		ReplyMarkup:     queueKeyboard(q),
	})
	if err != nil {
		return 0, err
	}
	return msg.MessageID, nil
}

func (m *Messenger) EditQueue(ctx context.Context, view application.QueueView) error {
	q := view.Queue
	if q.ChatID == 0 || q.MessageID == 0 {
		return nil
	}
	_, err := m.bot.EditMessageText(ctx, &telego.EditMessageTextParams{
		ChatID:      telego.ChatID{ID: q.ChatID},
		MessageID:   q.MessageID,
		Text:        renderQueue(view),
		ParseMode:   telego.ModeHTML,
		ReplyMarkup: queueKeyboard(q),
	})
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "message is not modified") {
		return nil
	}
	return err
}

func (m *Messenger) DeleteQueueMessage(ctx context.Context, chatID int64, messageID int) error {
	return m.bot.DeleteMessage(ctx, &telego.DeleteMessageParams{
		ChatID:    telego.ChatID{ID: chatID},
		MessageID: messageID,
	})
}

func (m *Messenger) Send(ctx context.Context, tgID int64, text string) error {
	_, err := m.bot.SendMessage(ctx, &telego.SendMessageParams{
		ChatID: telego.ChatID{ID: tgID},
		Text:   text,
	})
	return err
}

func (m *Messenger) SendMorning(ctx context.Context, tgID int64, msg application.MorningMessage) (int, error) {
	sent, err := m.bot.SendMessage(ctx, &telego.SendMessageParams{
		ChatID:      telego.ChatID{ID: tgID},
		Text:        msg.Text,
		ParseMode:   telego.ModeHTML,
		ReplyMarkup: morningKeyboard(msg.Buttons),
	})
	if err != nil {
		return 0, err
	}
	return sent.MessageID, nil
}

func (m *Messenger) EditMorning(ctx context.Context, tgID int64, messageID int, msg application.MorningMessage) error {
	_, err := m.bot.EditMessageText(ctx, &telego.EditMessageTextParams{
		ChatID:      telego.ChatID{ID: tgID},
		MessageID:   messageID,
		Text:        msg.Text,
		ParseMode:   telego.ModeHTML,
		ReplyMarkup: morningKeyboard(msg.Buttons),
	})
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "message is not modified") {
		return nil
	}
	return err
}

func morningKeyboard(rows [][]application.MorningButton) *telego.InlineKeyboardMarkup {
	kb := make([][]telego.InlineKeyboardButton, 0, len(rows))
	for _, row := range rows {
		r := make([]telego.InlineKeyboardButton, 0, len(row))
		for _, b := range row {
			r = append(r, telego.InlineKeyboardButton{Text: b.Text, CallbackData: b.CallbackData})
		}
		kb = append(kb, r)
	}
	return &telego.InlineKeyboardMarkup{InlineKeyboard: kb}
}

func queueKeyboard(q domain.Queue) *telego.InlineKeyboardMarkup {
	if !q.IsOpen {
		return &telego.InlineKeyboardMarkup{InlineKeyboard: [][]telego.InlineKeyboardButton{}}
	}
	id := itoa(q.ID)
	return kb(
		row(b("➕ Встать в очередь", "q|join|"+id), b("❌ Выйти", "q|leave|"+id)),
		row(b("⏬ Пропустить место", "q|skip|"+id)),
	)
}

func kb(rows ...[]telego.InlineKeyboardButton) *telego.InlineKeyboardMarkup {
	return &telego.InlineKeyboardMarkup{InlineKeyboard: rows}
}

func row(btns ...telego.InlineKeyboardButton) []telego.InlineKeyboardButton {
	return btns
}

func b(text, data string) telego.InlineKeyboardButton {
	return telego.InlineKeyboardButton{Text: text, CallbackData: data}
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
