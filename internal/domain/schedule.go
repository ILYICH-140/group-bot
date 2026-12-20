package domain

import (
	"sort"
	"strconv"
	"strings"
)

// Расписание звонков МИРЭА (пары 1..6).
var pairTimes = map[int]string{
	1: "09:00–10:30",
	2: "10:40–12:10",
	3: "12:40–14:10",
	4: "14:20–15:50",
	5: "16:20–17:50",
	6: "18:00–19:30",
}

// PairTime — время пары по номеру. Пустая строка, если номер некорректный.
func PairTime(pair int) string {
	return pairTimes[pair]
}

// IsValidPair — существует ли такая пара.
func IsValidPair(pair int) bool {
	_, ok := pairTimes[pair]
	return ok
}

// FormatPairsList — "1,3" → "09:00–10:30, 12:40–14:10".
func FormatPairsList(pairsStr string) string {
	if pairsStr == "" {
		return "не выбрано"
	}
	parts := strings.Split(pairsStr, ",")
	var valid []int
	for _, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil {
			continue
		}
		if _, ok := pairTimes[n]; ok {
			valid = append(valid, n)
		}
	}
	if len(valid) == 0 {
		return "не выбрано"
	}
	sort.Ints(valid)
	out := make([]string, 0, len(valid))
	for _, n := range valid {
		out = append(out, pairTimes[n])
	}
	return strings.Join(out, ", ")
}
