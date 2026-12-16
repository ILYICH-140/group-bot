package handlers

import (
	"testing"
	"time"
)

func TestEscapeMD(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Иванов Иван", "Иванов Иван"},           // обычное имя не меняется
		{"Анна*Петрова*", `Анна\*Петрова\*`},     // звёздочки ломают жирный текст
		{"Олег_Изучает_Go", `Олег\_Изучает\_Go`}, // подчёркивания ломают курсив
		{"`Николай`", "\\`Николай\\`"},           // бэктики ломают моноширинный текст
		{"[Староста]", `\[Староста]`},            // открывающая скобка ломает ссылки, закрывающая — нет
		{`a\b`, `a\\b`}, // сам бэкслеш тоже экранируется
	}
	for _, c := range cases {
		if got := escapeMD(c.in); got != c.want {
			t.Errorf("escapeMD(%q) = %q, хочу %q", c.in, got, c.want)
		}
	}
}

func TestFormatPairs(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", "не выбрано"},
		{"1", "09:00–10:30"},
		{"1,2", "09:00–12:10"},
		{"2,5", "10:40–17:50"}, // диапазон от начала 2-й до конца 5-й
		{"4,2", "10:40–15:50"}, // неотсортированный ввод должен сортироваться
		{"7,99", "не выбрано"}, // несуществующие пары отбрасываются
	}
	for _, c := range cases {
		if got := formatPairs(c.in); got != c.want {
			t.Errorf("formatPairs(%q) = %q, хочу %q", c.in, got, c.want)
		}
	}
}

func TestFormatElapsed(t *testing.T) {
	if got := formatElapsed(""); got != "" {
		t.Errorf("formatElapsed(\"\") = %q, хочу \"\"", got)
	}
	if got := formatElapsed("not-a-date"); got != "" {
		t.Errorf("formatElapsed(мусор) = %q, хочу \"\"", got)
	}
	// 90 минут назад -> "1h 30m"
	past := time.Now().UTC().Add(-90 * time.Minute).Format(time.RFC3339)
	if got := formatElapsed(past); got != "1h 30m" {
		t.Errorf("formatElapsed(90 минут назад) = %q, хочу \"1h 30m\"", got)
	}
}

func TestFormatWeekday(t *testing.T) {
	// 16.12.2026 — среда; проверяем, что день недели по-русски, а не "Wed"
	d := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	if got := formatWeekday(d); got != "16.12.2026 (Ср)" {
		t.Errorf("formatWeekday = %q, хочу \"16.12.2026 (Ср)\"", got)
	}
}

func TestTodayMSK(t *testing.T) {
	// Дата по Москве должна быть валидной строкой YYYY-MM-DD
	today := todayMSK()
	if _, err := time.Parse("2006-01-02", today); err != nil {
		t.Errorf("todayMSK() вернул невалидную дату %q: %v", today, err)
	}
}
