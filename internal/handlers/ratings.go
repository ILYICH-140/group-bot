package handlers

import (
	"fmt"
	"sort"
	"strings"

	"group-bot/internal/database"
	"group-bot/internal/models"

	tele "gopkg.in/telebot.v3"
)

// HandleRatingsMenu открывается по нажатию кнопки "📊 Рейтинг ответов"
func (h *BotHandler) HandleRatingsMenu(c tele.Context) error {
	student, err := h.GetCachedStudent(c.Sender().ID)
	if err != nil || student == nil {
		return nil
	}
	return h.renderRatingCard(c, student, "physics")
}

func (h *BotHandler) renderRatingCard(c tele.Context, viewer *models.Student, subject string) error {
	students, err := database.GetAllStudents(h.DB)
	if err != nil {
		return c.Send("Ошибка загрузки рейтинга.")
	}

	// Достаём баллы по нужному предмету и ищем минимум/максимум для светофора
	getScore := func(s models.Student) int {
		if subject == "physics" {
			return s.PhysicsAnswers
		}
		return s.HistoryAnswers
	}

	minScore, maxScore := 9999, 0
	for _, s := range students {
		sc := getScore(s)
		if sc < minScore {
			minScore = sc
		}
		if sc > maxScore {
			maxScore = sc
		}
	}

	// Сортируем: сверху те, у кого меньше ответов (чтобы сразу видеть, кому уступать доклад)
	sort.Slice(students, func(i, j int) bool {
		si, sj := getScore(students[i]), getScore(students[j])
		if si != sj {
			return si < sj
		}
		return students[i].FullName < students[j].FullName
	})

	subjTitle := "⚛️ Физика"
	if subject == "history" {
		subjTitle = "📜 История"
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("📊 **Рейтинг ответов: %s**\n", subjTitle))
	sb.WriteString("_🟢 — в приоритете | 🟡 — средне | 🔴 — много ответов_\n\n")

	for _, s := range students {
		sc := getScore(s)
		icon := "🟢"
		if maxScore > minScore {
			if sc == maxScore {
				icon = "🔴"
			} else if sc > minScore {
				icon = "🟡"
			}
		}
		sb.WriteString(fmt.Sprintf("%s **%d** — %s\n", icon, sc, escapeMD(s.FullName)))
	}

	menu := &tele.ReplyMarkup{}
	physLabel := "⚛️ Физика"
	histLabel := "📜 История"
	if subject == "physics" {
		physLabel = "📍 " + physLabel
	} else {
		histLabel = "📍 " + histLabel
	}

	var rows []tele.Row
	rows = append(rows, menu.Row(
		menu.Data(physLabel, "rate_tab", "physics"),
		menu.Data(histLabel, "rate_tab", "history"),
	))
	rows = append(rows, menu.Row(
		menu.Data("⬅️ В главное меню", "nav_main"),
	))

	menu.Inline(rows...)

	return h.sendOrEdit(c, sb.String(), menu, tele.ModeMarkdown)
}

func (h *BotHandler) HandleRatingCallback(c tele.Context) error {
	unique := strings.TrimSpace(c.Callback().Unique)
	data := strings.TrimSpace(c.Callback().Data)

	viewer, err := h.GetCachedStudent(c.Sender().ID)
	if err != nil || viewer == nil {
		return c.Respond()
	}

	switch unique {
	case "rate_tab":
		_ = c.Respond()
		return h.renderRatingCard(c, viewer, data)

	case "rate_edit":
		if viewer.Role != "admin" {
			return c.Respond()
		}
		_ = c.Respond()
		return h.renderRatingEditList(c, data)

	case "rate_add":
		if viewer.Role != "admin" {
			return c.Respond()
		}
		parts := strings.Split(data, "|")
		if len(parts) == 3 {
			subject := parts[0]
			var targetID int64
			var delta int
			fmt.Sscanf(parts[1], "%d", &targetID)
			fmt.Sscanf(parts[2], "%d", &delta)
			_ = database.AddSubjectAnswer(h.DB, targetID, subject, delta)
			h.ReloadStudentsCache() // иначе профиль покажет устаревшие баллы
			_ = c.Respond(&tele.CallbackResponse{Text: "Балл обновлён!"})
			return h.renderRatingEditList(c, subject)
		}

	case "rate_reset":
		if viewer.Role != "admin" {
			return c.Respond()
		}
		if !h.checkConfirm(c.Sender().ID, "rate_reset:"+data) {
			return c.Respond(&tele.CallbackResponse{Text: "⚠️ Нажми ещё раз за 5 сек, чтобы обнулить всю тему!", ShowAlert: true})
		}
		_ = database.ResetSubjectAnswers(h.DB, data)
		h.ReloadStudentsCache() // иначе профиль покажет устаревшие баллы
		_ = c.Respond(&tele.CallbackResponse{Text: "🔄 Счётчики по теме обнулены!"})
		return h.renderRatingCard(c, viewer, data)
	}

	return c.Respond()
}

func (h *BotHandler) renderRatingEditList(c tele.Context, subject string) error {
	students, _ := database.GetAllStudents(h.DB)
	menu := &tele.ReplyMarkup{}
	var rows []tele.Row

	for _, s := range students {
		sc := s.HistoryAnswers
		if subject == "physics" {
			sc = s.PhysicsAnswers
		}
		rows = append(rows, menu.Row(
			menu.Data(fmt.Sprintf("%s (%d)", s.FullName, sc), "rate_noop", ""),
			menu.Data("➕1", "rate_add", fmt.Sprintf("%s|%d|1", subject, s.ID)),
			menu.Data("➖1", "rate_add", fmt.Sprintf("%s|%d|-1", subject, s.ID)),
		))
	}
	rows = append(rows, menu.Row(menu.Data("⬅️ Назад к выбору предмета", "adm_rate_pick", "")))
	menu.Inline(rows...)

	subjName := "Физике"
	if subject == "history" {
		subjName = "Истории"
	}
	return h.sendOrEdit(c, fmt.Sprintf("✍️ **Начисление баллов по %s:**", subjName), menu, tele.ModeMarkdown)
}
