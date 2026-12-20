package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"group-bot/internal/domain"
)

const (
	settingVacationMode       = "vacation_mode"
	settingStudyWeekdays      = "study_weekdays"
	settingTrustedSilentAfter = "trusted_silent_after"
	settingLastMorningNotify  = "last_morning_notify_date"
	settingLastDailyIll       = "last_daily_ill_date"
)

func (s *Service) RunMorningNotify(ctx context.Context, now time.Time) error {
	if s.morning == nil {
		return nil
	}
	nowMSK := now.In(domain.MSK())
	if h := nowMSK.Hour(); h < 8 || h >= 12 {
		return nil
	}
	today := nowMSK.Format("2006-01-02")
	groups, err := s.groups.List(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, g := range groups {
		if last, _ := s.settings.Get(ctx, g.ID, settingLastMorningNotify); last == today {
			continue
		}
		vacation, _ := s.settings.Get(ctx, g.ID, settingVacationMode)
		if vacation == "1" {
			_ = s.settings.Set(ctx, g.ID, settingLastMorningNotify, today)
			continue
		}
		weekdays, _ := s.settings.Get(ctx, g.ID, settingStudyWeekdays)
		if weekdays == "" {
			weekdays = "1,2,3,4,5,6"
		}
		todayCode := fmt.Sprintf("%d", int(nowMSK.Weekday()))
		if !containsCode(weekdays, todayCode) {
			_ = s.settings.Set(ctx, g.ID, settingLastMorningNotify, today)
			continue
		}
		_ = s.settings.Set(ctx, g.ID, settingLastMorningNotify, today)

		students, err := s.students.ListByGroup(ctx, g.ID)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		atts, _ := s.attendance.ListByDate(ctx, g.ID, today)
		attSet := make(map[int64]struct{}, len(atts))
		for _, a := range atts {
			attSet[a.StudentID] = struct{}{}
		}
		silentAfter, _ := s.settings.Get(ctx, g.ID, settingTrustedSilentAfter)

		for _, st := range students {
			if !st.RemindEnabled || st.IsIll {
				continue
			}
			if _, ok := attSet[st.ID]; ok {
				continue
			}
			msg, isSilent := morningMessage(st, today, nowMSK.Format("02.01"), silentAfter)
			if st.IsTrusted {
				if isSilent && st.LastMorningMsg != 0 {
					if err := s.morning.EditMorning(ctx, st.TelegramID, st.LastMorningMsg, msg); err == nil {
						continue
					}
				}
				id, err := s.morning.SendMorning(ctx, st.TelegramID, msg)
				if err != nil {
					errs = append(errs, err)
					continue
				}
				if id != 0 {
					st.LastMorningMsg = id
					_ = s.students.Update(ctx, st)
				}
			} else {
				if _, err := s.morning.SendMorning(ctx, st.TelegramID, msg); err != nil {
					errs = append(errs, err)
				}
			}
		}
	}
	return errors.Join(errs...)
}

func containsCode(csv, code string) bool {
	for _, p := range strings.Split(csv, ",") {
		if strings.TrimSpace(p) == code {
			return true
		}
	}
	return false
}

func morningMessage(st domain.Student, today, ddmm, silentAfter string) (MorningMessage, bool) {
	if st.IsTrusted {
		isSilent := silentAfter != "" && today >= silentAfter
		text := fmt.Sprintf("⭐ <b>Доброе утро (%s)!</b> Ты отмечен на все пары автоматически.\nЕсли сегодня планы изменились — выбери вариант ниже:", ddmm)
		return MorningMessage{
			Text: text,
			Buttons: [][]MorningButton{
				{
					{Text: "❌ Сегодня пропускаю", CallbackData: "att|set|" + today + "|absent"},
					{Text: "🕒 Выбрать пары", CallbackData: "att|part|" + today},
				},
			},
		}, isSilent
	}
	text := fmt.Sprintf("⏰ <b>Доброе утро!</b> Отметь посещаемость на сегодня (%s):", ddmm)
	return MorningMessage{
		Text: text,
		Buttons: [][]MorningButton{
			{
				{Text: "✅ Буду весь день", CallbackData: "att|set|" + today + "|present"},
				{Text: "❌ Отсутствую", CallbackData: "att|set|" + today + "|absent"},
			},
			{
				{Text: "🕒 Выбрать пары", CallbackData: "att|part|" + today},
			},
		},
	}, false
}
