package handlers

import (
	"testing"

	"group-bot/internal/database"

	tele "gopkg.in/telebot.v3"
)

func TestAdminMenuAccess(t *testing.T) {
	h, _ := newTestHandler(t, defaultStudents(), false)

	c := newMockPrivate(2)
	if err := h.HandleAdminMenu(c); err != nil {
		t.Fatal(err)
	}
	if len(c.sent) != 0 {
		t.Fatalf("student must not see admin menu: %v", c.sent)
	}

	c = newMockPrivate(1)
	if err := h.HandleAdminMenu(c); err != nil {
		t.Fatal(err)
	}
	mustContain(t, lastSent(c), "Панель старосты")
	btns := lastSentButtons(c)
	mustContainButton(t, btns, "📊 Сводка на сегодня")
	mustContainButton(t, btns, "✍️ Отметить группу")
	mustContainButton(t, btns, "➕ Создать очередь")
	mustContainButton(t, btns, "⚙️ Управление очередями")
	mustContainButton(t, btns, "📈 Баллы (Физ/Ист)")
	mustContainButton(t, btns, "🟢 Надёжные люди")
	mustContainButton(t, btns, "🗓 График учёбы / Каникулы")
	mustContainButton(t, btns, "📉 Отчёт за неделю")
	mustContainButton(t, btns, "⬅️ В главное меню")

	c = newMockCallback(2, tele.ChatPrivate, "adm_back", "")
	if err := h.HandleAdminCallback(c); err != nil {
		t.Fatal(err)
	}
	if lastRespond(c) != "Нет прав доступа" {
		t.Fatalf("respond=%q", lastRespond(c))
	}
}

func TestAdminCallbacks(t *testing.T) {
	t.Run("back", func(t *testing.T) {
		h, _ := newTestHandler(t, defaultStudents(), false)
		c := newMockCallback(1, tele.ChatPrivate, "adm_back", "")
		if err := h.HandleAdminCallback(c); err != nil {
			t.Fatal(err)
		}
		mustContain(t, lastEdited(c), "Панель старосты")
	})

	t.Run("toggle day", func(t *testing.T) {
		h, _ := newTestHandler(t, defaultStudents(), false)
		c := newMockCallback(1, tele.ChatPrivate, "adm_toggle_day", "0")
		if err := h.HandleAdminCallback(c); err != nil {
			t.Fatal(err)
		}
		mustContain(t, lastRespond(c), "График обновлён")
		mustContain(t, lastEdited(c), "График учёбы и рассылки")
		mustContainButton(t, lastEditedButtons(c), "✅ Вс")
		if v, _ := database.GetSetting(h.DB, "study_weekdays"); v != "1,2,3,4,5,6,0" {
			t.Fatalf("study_weekdays=%q", v)
		}
	})

	t.Run("summary", func(t *testing.T) {
		h, _ := newTestHandler(t, defaultStudents(), false)
		today := todayMSK()
		_ = database.SetAttendance(h.DB, 2, today, "present", "all", "self")
		_ = database.ToggleTrusted(h.DB, 3)

		c := newMockCallback(1, tele.ChatPrivate, "adm_summary", "")
		if err := h.HandleAdminCallback(c); err != nil {
			t.Fatal(err)
		}
		mustContain(t, lastEdited(c), "Сводка посещаемости")
		mustContain(t, lastEdited(c), "Итого на парах: **2 из 3**")
	})

	t.Run("manual list", func(t *testing.T) {
		h, _ := newTestHandler(t, defaultStudents(), false)
		today := todayMSK()
		_ = database.SetAttendance(h.DB, 2, today, "present", "all", "self")
		_ = database.ToggleTrusted(h.DB, 3)

		c := newMockCallback(1, tele.ChatPrivate, "adm_manual_list", "")
		if err := h.HandleAdminCallback(c); err != nil {
			t.Fatal(err)
		}
		mustContain(t, lastEdited(c), "Ручная отметка на сегодня")
		btns := lastEditedButtons(c)
		mustContainButton(t, btns, "✅ Иванов Иван")
		mustContainButton(t, btns, "✅ Петров Пётр")
		mustContainButton(t, btns, "⏳ Админ Админович")
	})

	t.Run("man pick", func(t *testing.T) {
		h, _ := newTestHandler(t, defaultStudents(), false)
		today := todayMSK()
		_ = database.SetAttendance(h.DB, 2, today, "present", "all", "self")

		c := newMockCallback(1, tele.ChatPrivate, "adm_man_pick", "2")
		if err := h.HandleAdminCallback(c); err != nil {
			t.Fatal(err)
		}
		mustContain(t, lastEdited(c), "Ручная отметка")
		mustContain(t, lastEdited(c),