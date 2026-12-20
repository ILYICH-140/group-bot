package telegram

import (
	"strings"
	"testing"

	"group-bot/internal/application"
	"group-bot/internal/domain"
)

func TestRenderQueue(t *testing.T) {
	view := application.QueueView{
		Queue: domain.Queue{
			ID: 1, Title: "АиСД <script>", LessonDate: "2026-12-19",
			PairNumber: 2, IsOpen: true, ChatID: -1, TopicID: 5, MessageID: 10,
		},
		Lines: []application.QueueLine{
			{Position: 1, TelegramID: 100, FullName: "Иванов <Иван>", IsPresent: true},
			{Position: 2, TelegramID: 101, FullName: "Петров", IsPresent: false},
		},
	}
	out := renderQueue(view)
	if !strings.Contains(out, "АиСД &lt;script&gt;") {
		t.Fatalf("title not escaped: %q", out)
	}
	if !strings.Contains(out, "Иванов &lt;Иван&gt;") {
		t.Fatalf("name not escaped: %q", out)
	}
	if !strings.Contains(out, "[Нет на паре]") {
		t.Fatalf("missing absence mark: %q", out)
	}
	if strings.Contains(out, "&lt;script&gt;") == false {
		t.Fatal("expected escaping")
	}

	// закрытая очередь без open_at
	view.Queue.IsOpen = false
	out = renderQueue(view)
	if !strings.Contains(out, "Запись закрыта") {
		t.Fatalf("closed status missing: %q", out)
	}

	// запланированная очередь
	view.Queue.OpenAt = "2026-12-19 20:00"
	out = renderQueue(view)
	if !strings.Contains(out, "откроется автоматически в 20:00") {
		t.Fatalf("scheduled status missing: %q", out)
	}
}
