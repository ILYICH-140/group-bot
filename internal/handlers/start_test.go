package handlers

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"group-bot/internal/database"

	tele "gopkg.in/telebot.v3"
)

func TestStartCacheStateConfirm(t *testing.T) {
	h, db := newTestHandler(t, defaultStudents(), false)

	st, err := h.GetCachedStudent(2)
	if err != nil || st == nil || st.FullName != "Иванов Иван" {
		t.Fatalf("GetCachedStudent: %+v %v", st, err)
	}
	if st, err := h.GetCachedStudent(999); err != nil || st != nil {
		t.Fatalf("missing student: %+v %v", st, err)
	}

	list := h.GetCachedStudents()
	if len(list) != 3 {
		t.Fatalf("list len=%d", len(list))
	}
	if list[0].FullName != "Админ Админович" || list[1].FullName != "Иванов Иван" || list[2].FullName != "Петров Пётр" {
		t.Fatalf("order=%+v", list)
	}
	list[0].FullName = "MUTATED"
	if h.GetCachedStudents()[0].FullName != "Админ Админович" {
		t.Fatal("GetCachedStudents must return copy")
	}

	if err := database.CreateStudent(db, 999, "Новиков Николай", "student"); err != nil {
		t.Fatal(err)
	}
	st, _ = h.GetCachedStudent(999)
	if st == nil || st.FullName != "Новиков Николай" {
		t.Fatalf("new student not cached: %+v", st)
	}
	if len(h.GetCachedStudents()) != 4 {
		t.Fatalf("cache list not updated")
	}

	h.setState(2, "x")
	if h.getState(2) != "x" {
		t.Fatal("state not set")
	}
	h.setState(2, "")
	if h.getState(2) != "" {
		t.Fatal("state not cleared")
	}

	if h.checkConfirm(2, "a") {
		t.Fatal("first confirm must be false")
	}
	if !h.checkConfirm(2, "a") {
		t.Fatal("second confirm must be true")
	}
	if h.checkConfirm(2, "b") {
		t.Fatal("different key must be false")
	}

	h.mu.Lock()
	h.confirms["2:b"] = time.Now().Add(-6 * time.Second)
	h.mu.Unlock()
	if h.checkConfirm(2, "b") {
		t.Fatal("expired confirm must be false")
	}
	if !h.checkConfirm(2, "b") {
		t.Fatal("fresh confirm after expiry must be true")
	}
}

func TestStartSendOrEdit(t *testing.T) {
	h, _ := newTestHandler(t, defaultStudents(), false)

	c := newMockPrivate(2)
	if err := h.sendOrEdit(c, "hello"); err != nil {
		t.Fatal(err)
	}
	if lastSent(c) != "hello" || len(c.edited) != 0 {
		t.Fatalf("send path: sent=%v edited=%v", c.sent, c.edited)
	}

	c = newMockCallback(2, tele.ChatPrivate, "nav_main", "")
	if err := h.sendOrEdit(c, "hello"); err != nil {
		t.Fatal(err)
	}
	if lastEdited(c) != "hello" || len(c.sent) != 0 {
		t.Fatalf("edit path: sent=%v edited=%v", c.sent, c.edited)
	}

	c = newMockCallback(2, tele.ChatPrivate, "nav_main", "")
	c.editErr = errors.New("Bad Request: message is not modified")
	if err := h.sendOrEdit(c, "hello"); err != nil {
		t.Fatal(err)
	}
	if len(c.sent) != 0 || len(c.edited) != 0 {
		t.Fatalf("not modified must be ignored: sent=%v edited=%v", c.sent, c.edited)
	}

	c = newMockCallback(2, tele.ChatPrivate, "nav_main", "")
	c.editErr = errors.New("some error")
	if err := h.sendOrEdit(c, "hello"); err != nil {
		t.Fatal(err)
	}
	if lastSent(c) != "hello" || len(c.edited) != 0 {
		t.Fatalf("fallback send path: sent=%v edited=%v", c.sent, c.edited)
	}
}

func TestStartHandleStart(t *testing.T) {
	h, _ := newTestHandler(t, defaultStudents(), false)

	c := newMockCallback(2, tele.ChatGroup, "", "")
	if err := h.HandleStart(c); err != nil {
		t.Fatal(err)
	}
	if len(c.sent) != 0 {
		t.Fatalf("group chat must be ignored: %v", c.sent)
	}

	c = newMockPrivate(999)
	if err := h.HandleStart(c); err != nil {
		t.Fatal(err)
	}
	mustContain(t, lastSent(c), "Доступ закрыт")

	c = newMockPrivate(2)
	if err := h.HandleStart(c); err != nil {
		t.Fatal(err)
	}
	if len(c.sent) != 2 {
		t.Fatalf("sent=%v", c.sent)
	}
	mustContain(t, c.sent[0], "Убираю старую клавиатуру")
	mustContain(t, c.sent[1], "Привет")
	mustContain(t, c.sent[1], "Иванов Иван")
	btns := lastSentButtons(c)
	mustContainButton(t, btns, "📅 Моя посещаемость")
	mustContainButton(t, btns, "📋 Очереди")
	mustContainButton(t, btns, "📊 Рейтинг ответов")
	mustContainButton(t, btns, "👤 Мой профиль")
	mustNotContainButton(t, btns, "👑 Панель старосты")

	c = newMockPrivate(1)
	if err := h.HandleStart(c); err != nil {
		t.Fatal(err)
	}
	mustContainButton(t, lastSentButtons(c), "👑 Панель старосты")
}

func TestStartHandleText(t *testing.T) {
	h, _ := newTestHandler(t, defaultStudents(), false)

	c := newMockPrivate(2)
	c.text = "hello"
	if err := h.HandleText(c); err != nil {
		t.Fatal(err)
	}
	if len(c.sent) != 0 {
		t.Fatalf("unexpected send: %v", c.sent)
	}

	h.setState(2, "wait_queue_time:"+todayMSK()+"|1")
	c = newMockPrivate(2)
	c.text = "25:99"
	if err := h.HandleText(c); err != nil {
		t.Fatal(err)
	}
	mustContain(t, lastSent(c), "Неверный формат времени")

	now := nowMSK()
	if now.Hour()*60+now.Minute() > 0 {
		pastMin := now.Hour()*60 + now.Minute() - 1
		pastTime := fmt.Sprintf("%02d:%02d", pastMin/60, pastMin%60)
		h.setState(2, "wait_queue_time:"+todayMSK()+"|1")
		c = newMockPrivate(2)
		c.text = pastTime
		if err := h.HandleText(c); err != nil {
			t.Fatal(err)
		}
		mustContain(t, lastSent(c), "Это время уже прошло")
	}

	future := nowMSK().AddDate(0, 0, 1).Format("2006-01-02")
	h.setState(2, "wait_queue_time:"+future+"|1")
	c = newMockPrivate(2)
	c.text = "10:00"
	if err := h.HandleText(c); err != nil {
		t.Fatal(err)
	}
	mustContain(t, lastSent(c), "Шаг 4/4")
	wantState := "wait_queue_title:" + future + "|1|" + future + " 10:00"
	if got := h.getState(2); got != wantState {
		t.Fatalf("state=%q want %q", got, wantState)
	}

	h.setState(2, "wait_queue_title:"+future+"|1|now")
	c = newMockPrivate(2)
	c.text = "A"
	if err := h.HandleText(c); err != nil {
		t.Fatal(err)
	}
	mustContain(t, lastSent(c), "слишком короткое")

	h.setState(2, "wait_queue_title:"+future+"|1|now")
	c = newMockPrivate(2)
	c.text = "АиСД"
	if err := h.HandleText(c); err != nil {
		t.Fatal(err)
	}
	mustContain(t, lastSent(c), "Сначала привяжи топик")
	if h.getState(2) != "" {
		t.Fatalf("state not cleared: %q", h.getState(2))
	}
}

func TestStartNav(t *testing.T) {
	h, _ := newTestHandler(t, defaultStudents(), false)

	cases := []struct {
		name       string
		sender     int64
		unique     string
		wantEdit   string
		wantButton string
	}{
		{"main", 2, "nav_main", "Привет", "📅 Моя посещаемость"},
		{"attend", 2, "nav_attend", "Посещаемость", "✅ Весь день"},
		{"queues", 2, "nav_queues", "Очереди на сдачу", "⬅️ В главное меню"},
		{"ratings", 2, "nav_ratings", "Рейтинг ответов", "📍 ⚛️ Физика"},
		{"profile", 2, "nav_profile", "Профиль", "🔔 Напоминалка"},
		{"admin", 1, "nav_admin", "Панель старосты", "📊 Сводка на сегодня"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := newMockCallback(tc.sender, tele.ChatPrivate, tc.unique, "")
			if err := h.HandleNavCallback(c); err != nil {
				t.Fatalf("HandleNavCallback: %v", err)
			}
			mustContain(t, lastEdited(c), tc.wantEdit)
			mustContainButton(t, lastEditedButtons(c), tc.wantButton)
		})
	}

	c := newMockCallback(2, tele.ChatPrivate, "nav_admin", "")
	if err := h.HandleNavCallback(c); err != nil {
		t.Fatal(err)
	}
	if len(c.edited) != 0 {
		t.Fatalf("student must not get admin edit: %v", c.edited)
	}
}

func TestProfileCallbacks(t *testing.T) {
	h, _ := newTestHandler(t, defaultStudents(), false)

	// обычный профиль
	c := newMockPrivate(2)
	if err := h.HandleProfile(c); err != nil {
		t.Fatal(err)
	}
	mustContain(t, lastSent(c), "Обычный режим")
	mustContain(t, lastSent(c), "Иванов Иван")
	mustContainButton(t, lastSentButtons(c), "🤒 Я на больничном")
	mustContainButton(t, lastSentButtons(c), "🔔 Напоминалка (08:00): ВКЛ")

	// больничный toggle
	c = newMockCallback(2, tele.ChatPrivate, "prof_toggle_ill", "")
	if err := h.HandleProfileCallback(c); err != nil {
		t.Fatal(err)
	}
	mustContain(t, lastRespond(c), "Режим больничного включён")
	mustContain(t, lastEdited(c), "На больничном")
	mustContainButton(t, lastEditedButtons(c), "✅ Я выздоровел")

	c = newMockCallback(2, tele.ChatPrivate, "prof_toggle_ill", "")
	if err := h.HandleProfileCallback(c); err != nil {
		t.Fatal(err)
	}
	mustContain(t, lastRespond(c), "С выздоровлением")
	mustContain(t, lastEdited(c), "Обычный режим")
	mustContainButton(t, lastEditedButtons(c), "🤒 Я на больничном")

	// напоминалка
	c = newMockCallback(2, tele.ChatPrivate, "prof_toggle_remind", "")
	if err := h.HandleProfileCallback(c); err != nil {
		t.Fatal(err)
	}
	mustContain(t, lastRespond(c), "Настройка напоминаний обновлена")
	mustContainButton(t, lastEditedButtons(c), "🔕 Напоминалка (08:00): ВЫКЛ")

	c = newMockCallback(2, tele.ChatPrivate, "prof_toggle_remind", "")
	if err := h.HandleProfileCallback(c); err != nil {
		t.Fatal(err)
	}
	mustContainButton(t, lastEditedButtons(c), "🔔 Напоминалка (08:00): ВКЛ")

	// refresh
	c = newMockCallback(2, tele.ChatPrivate, "prof_refresh", "")
	if err := h.HandleProfileCallback(c); err != nil {
		t.Fatal(err)
	}
	mustContain(t, lastRespond(c), "Профиль обновлён")

	// неизвестный студент
	c = newMockPrivate(999)
	if err := h.HandleProfile(c); err != nil {
		t.Fatal(err)
	}
	if len(c.sent) != 0 {
		t.Fatal("unknown student must get nothing")
	}

	// групповой чат
	c = newMockCallback(2, tele.ChatGroup, "nav_profile", "")
	if err := h.HandleProfile(c); err != nil {
		t.Fatal(err)
	}
	if len(c.sent) != 0 || len(c.edited) != 0 {
		t.Fatal("group chat must be ignored")
	}
}
