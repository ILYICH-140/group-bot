package handlers

import (
	"testing"

	"group-bot/internal/database"

	tele "gopkg.in/telebot.v3"
)

func TestAttendanceMenu(t *testing.T) {
	h, _ := newTestHandler(t, defaultStudents(), false)

	c := newMockPrivate(999)
	if err := h.HandleAttendanceMenu(c); err != nil {
		t.Fatal(err)
	}
	mustContain(t, lastSent(c), "Сначала зарегистрируйся")

	c = newMockPrivate(2)
	if err := h.HandleAttendanceMenu(c); err != nil {
		t.Fatal(err)
	}
	msg := lastSent(c)
	mustContain(t, msg, "Посещаемость на сегодня")
	mustContain(t, msg, "Иванов Иван")
	mustContain(t, msg, "Ещё не отмечено")
	btns := lastSentButtons(c)
	mustContainButton(t, btns, "✅ Весь день")
	mustContainButton(t, btns, "🌗 Частично")
	mustContainButton(t, btns, "❌ Отсутствую")
	mustContainButton(t, btns, "🤒 Больничный")
	mustContainButton(t, btns, "🗓 Отметиться на другой день")
	mustNotContainButton(t, btns, "🔄 Сбросить отметку")

	if err := database.ToggleTrusted(h.DB, 2); err != nil {
		t.Fatal(err)
	}
	h.ReloadStudentsCache()
	c = newMockPrivate(2)
	if err := h.HandleAttendanceMenu(c); err != nil {
		t.Fatal(err)
	}
	mustContain(t, lastSent(c), "Весь день")

	c = newMockCallback(2, tele.ChatPrivate, "att_back", "2026-12-25")
	if err := h.HandleAttendanceCallback(c); err != nil {
		t.Fatal(err)
	}
	mustContain(t, lastEdited(c), "25.12.2026")
	mustNotContain(t, lastEdited(c), "на сегодня")
}

func TestAttendanceSetAndPartial(t *testing.T) {
	h, _ := newTestHandler(t, defaultStudents(), false)
	today := todayMSK()

	c := newMockCallback(2, tele.ChatPrivate, "att_set", today+"|present")
	if err := h.HandleAttendanceCallback(c); err != nil {
		t.Fatal(err)
	}
	mustContain(t, lastRespond(c), "Статус сохранён")
	mustContain(t, lastEdited(c), "Присутствую (весь день)")
	if att, _ := database.GetAttendance(h.DB, 2, today); att == nil || att.Status != "present" || att.AttendedPairs != "all" {
		t.Fatalf("db present=%+v", att)
	}

	c = newMockCallback(2, tele.ChatPrivate, "att_set", today+"|absent")
	if err := h.HandleAttendanceCallback(c); err != nil {
		t.Fatal(err)
	}
	mustContain(t, lastEdited(c), "Отсутствую")
	if att, _ := database.GetAttendance(h.DB, 2, today); att == nil || att.Status != "absent" {
		t.Fatalf("db absent=%+v", att)
	}

	c = newMockCallback(2, tele.ChatPrivate, "att_set", today+"|ill")
	if err := h.HandleAttendanceCallback(c); err != nil {
		t.Fatal(err)
	}
	mustContain(t, lastEdited(c), "Больничный")
	if att, _ := database.GetAttendance(h.DB, 2, today); att == nil || att.Status != "ill" {
		t.Fatalf("db ill=%+v", att)
	}

	c = newMockCallback(2, tele.ChatPrivate, "att_reset", today)
	if err := h.HandleAttendanceCallback(c); err != nil {
		t.Fatal(err)
	}
	mustContain(t, lastRespond(c), "Отметка сброшена")
	mustContain(t, lastEdited(c), "Ещё не отмечено")
	if att, _ := database.GetAttendance(h.DB, 2, today); att != nil {
		t.Fatalf("db after reset=%+v", att)
	}

	c = newMockCallback(2, tele.ChatPrivate, "att_part_open", today+"|")
	if err := h.HandleAttendanceCallback(c); err != nil {
		t.Fatal(err)
	}
	mustContain(t, lastEdited(c), "Частичное присутствие")
	mustContainButton(t, lastEditedButtons(c), "09:00–10:30")
	mustContainButton(t, lastEditedButtons(c), "💾 Сохранить время")

	c = newMockCallback(2, tele.ChatPrivate, "att_part_toggle", today+"||3")
	if err := h.HandleAttendanceCallback(c); err != nil {
		t.Fatal(err)
	}
	mustContainButton(t, lastEditedButtons(c), "✅ 12:40–14:10")

	c = newMockCallback(2, tele.ChatPrivate, "att_part_save", today+"|3")
	if err := h.HandleAttendanceCallback(c); err != nil {
		t.Fatal(err)
	}
	mustContain(t, lastRespond(c), "Время сохранено")
	mustContain(t, lastEdited(c), "Частично (буду: 12:40–14:10)")
	if att, _ := database.GetAttendance(h.DB, 2, today); att == nil || att.Status != "partial" || att.AttendedPairs != "3" {
		t.Fatalf("db partial=%+v", att)
	}

	c = newMockCallback(2, tele.ChatPrivate, "att_part_save", today+"|")
	if err := h.HandleAttendanceCallback(c); err != nil {
		t.Fatal(err)
	}
	mustContain(t, lastRespond(c), "Выбери хотя бы один интервал")
	if len(c.responded) == 0 || !c.responded[len(c.responded)-1].ShowAlert {
		t.Fatal("expected ShowAlert")
	}

	c = newMockCallback(2, tele.ChatPrivate, "att_pick_day", "")
	if err := h.HandleAttendanceCallback(c); err != nil {
		t.Fatal(err)
	}
	mustContain(t, lastEdited(c), "Выбери дату")
	mustContainButton(t, lastEditedButtons(c), "Сегодня —")
}

func TestAttendanceUnknownStudent(t *testing.T) {
	h, _ := newTestHandler(t, defaultStudents(), false)
	c := newMockCallback(999, tele.ChatPrivate, "att_set", "2026-12-16|present")
	if err := h.HandleAttendanceCallback(c); err != nil {
		t.Fatal(err)
	}
	mustContain(t, lastRespond(c), "Ошибка профиля")
}
