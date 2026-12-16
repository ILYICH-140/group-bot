package main

import (
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"group-bot/internal/config"
	"group-bot/internal/database"
	"group-bot/internal/handlers"

	tele "gopkg.in/telebot.v3"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Ошибка конфигурации: %v", err)
	}

	db, err := database.InitDB(cfg.DB)
	if err != nil {
		log.Fatalf("Ошибка базы данных: %v", err)
	}
	defer db.Close()

	// Загружаем список из 31 студента группы в БД
	if err := database.SeedStudents(db, cfg.Students, cfg.AdminID, cfg.DeputyID); err != nil {
		log.Fatalf("Ошибка загрузки списка группы: %v", err)
	}
	if val, _ := database.GetSetting(db, "trusted_silent_after"); val == "" {
		silentDate := time.Now().AddDate(0, 0, 7).Format("2006-01-02")
		_ = database.SetSetting(db, "trusted_silent_after", silentDate)
	}

	log.Println("База данных SQLite и список группы успешно подключены!")

	// Настраиваем HTTP-клиент с поддержкой прокси из .env
	httpClient := &http.Client{Timeout: 15 * time.Second}
	if cfg.ProxyURL != "" {
		proxyURL, err := url.Parse(cfg.ProxyURL)
		if err != nil {
			log.Fatalf("Неверный формат PROXY_URL: %v", err)
		}
		httpClient.Transport = &http.Transport{
			Proxy: http.ProxyURL(proxyURL),
		}
		log.Printf("Используется прокси: %s", cfg.ProxyURL)
	}

	pref := tele.Settings{
		Token:  cfg.BotToken,
		Poller: &tele.LongPoller{Timeout: 10 * time.Second},
		Client: httpClient,
	}

	b, err := tele.NewBot(pref)
	if err != nil {
		log.Fatalf("Ошибка запуска бота: %v", err)
	}

	// Защита от спама/троллей (не чаще 1 действия в 350 мс на пользователя)
	var spamMu sync.Mutex
	lastAction := make(map[int64]time.Time)
	b.Use(func(next tele.HandlerFunc) tele.HandlerFunc {
		return func(c tele.Context) error {
			if c.Sender() != nil {
				uid := c.Sender().ID
				spamMu.Lock()
				last, exists := lastAction[uid]
				now := time.Now()
				if exists && now.Sub(last) < 350*time.Millisecond {
					spamMu.Unlock()
					if c.Callback() != nil {
						return c.Respond(&tele.CallbackResponse{Text: "Не так быстро!"})
					}
					return nil
				}
				lastAction[uid] = now
				spamMu.Unlock()
			}
			return next(c)
		}
	})

	h := handlers.NewBotHandler(db, cfg.AdminID, cfg.AllowGuests)

	b.Handle("/start", h.HandleStart)
	b.Handle("/settopic", h.HandleSetTopic)
	b.Handle("📅 Моя посещаемость", h.HandleAttendanceMenu)
	b.Handle("📋 Очереди", h.HandleQueuesMenu)
	b.Handle("👑 Панель старосты", h.HandleAdminMenu)
	b.Handle("📊 Рейтинг ответов", h.HandleRatingsMenu)
	b.Handle("👤 Мой профиль", h.HandleProfile)
	b.Handle(&tele.InlineButton{Unique: "prof_toggle_ill"}, h.HandleProfileCallback)
	b.Handle(&tele.InlineButton{Unique: "prof_toggle_remind"}, h.HandleProfileCallback)
	b.Handle(&tele.InlineButton{Unique: "prof_refresh"}, h.HandleProfileCallback)
	b.Handle(&tele.InlineButton{Unique: "nav_main"}, h.HandleNavCallback)
	b.Handle(&tele.InlineButton{Unique: "nav_attend"}, h.HandleNavCallback)
	b.Handle(&tele.InlineButton{Unique: "nav_queues"}, h.HandleNavCallback)
	b.Handle(&tele.InlineButton{Unique: "nav_ratings"}, h.HandleNavCallback)
	b.Handle(&tele.InlineButton{Unique: "nav_profile"}, h.HandleNavCallback)
	b.Handle(&tele.InlineButton{Unique: "nav_admin"}, h.HandleNavCallback)
	b.Handle(tele.OnText, h.HandleText)

	// Единый маршрутизатор inline-кнопок (напрямую парсим сырой Data от Telegram)
	b.Handle(tele.OnCallback, func(c tele.Context) error {
		raw := strings.TrimPrefix(strings.TrimSpace(c.Callback().Data), "\f")
		parts := strings.SplitN(raw, "|", 2)
		unique := parts[0]
		payload := ""
		if len(parts) == 2 {
			payload = parts[1]
		}

		c.Callback().Unique = unique
		c.Callback().Data = payload

		who := fmt.Sprintf("id=%d", c.Sender().ID)
		if st, _ := h.GetCachedStudent(c.Sender().ID); st != nil {
			who = st.FullName
		}
		log.Printf("[CALLBACK] %s | btn=%q data=%q", who, unique, payload)

		if strings.HasPrefix(unique, "adm_") {
			return h.HandleAdminCallback(c)
		}
		if strings.HasPrefix(unique, "q_") {
			return h.HandleQueueCallback(c)
		}
		if strings.HasPrefix(unique, "rate_") {
			return h.HandleRatingCallback(c)
		}
		if strings.HasPrefix(unique, "nav_") {
			return h.HandleNavCallback(c)
		}
		if strings.HasPrefix(unique, "prof_") {
			return h.HandleProfileCallback(c)
		}

		return h.HandleAttendanceCallback(c)
	})

	// Фоновый воркер для автоматического открытия очередей и утренних уведомлений по МСК
	go func() {
		msk, err := time.LoadLocation("Europe/Moscow")
		if err != nil {
			msk = time.FixedZone("MSK", 3*3600)
		}

		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		lastRemindDate := ""
		lastIllDate := ""

		for range ticker.C {
			now := time.Now().In(msk)
			nowStr := now.Format("2006-01-02 15:04")

			readyQueues, err := database.GetQueuesReadyToOpen(db, nowStr)
			if err == nil {
				for _, q := range readyQueues {
					_ = database.MarkQueueOpened(db, q.ID)
					q.IsOpen = true
					q.OpenAt = ""
					_ = h.RefreshTopicQueueMessage(b, &q)
				}
			}

			today := now.Format("2006-01-02")

			// Автопродление больничного и сброс истёкших страйков (раз в день после 00:05 МСК)
			if lastIllDate != today && now.Hour() == 0 && now.Minute() >= 5 {
				lastIllDate = today
				_ = database.ResetExpiredStrikes(db)
				h.ReloadStudentsCache()
				if students, err := database.GetAllStudents(db); err == nil {
					for _, s := range students {
						if s.IsIll {
							_ = database.SetAttendance(db, s.ID, today, "ill", "", "auto")
						}
					}
				}
			}

			// Утренняя рассылка в 08:00 МСК (окно 08:00–08:05)
			if now.Hour() == 8 && now.Minute() <= 5 && lastRemindDate != today {
				lastRemindDate = today

				vacation, _ := database.GetSetting(db, "vacation_mode")
				if vacation == "1" {
					log.Printf("[NOTIFY] %s: рассылка пропущена (включён режим Каникулы/Сессия)", today)
					continue
				}

				studyWeekdays, _ := database.GetSetting(db, "study_weekdays")
				if studyWeekdays == "" {
					studyWeekdays = "1,2,3,4,5,6"
				}
				todayCode := fmt.Sprintf("%d", int(now.Weekday()))
				isStudyDay := false
				for _, d := range strings.Split(studyWeekdays, ",") {
					if d == todayCode {
						isStudyDay = true
						break
					}
				}
				if !isStudyDay {
					log.Printf("[NOTIFY] %s: рассылка пропущена (выходной день по графику группы)", today)
					continue
				}

				if students, err := database.GetAllStudents(db); err == nil {
					sentCount, editedCount, errCount := 0, 0, 0
					for _, s := range students {
						if !s.RemindEnabled || s.IsIll {
							continue
						}
						att, _ := database.GetAttendance(db, s.ID, today)
						if att != nil {
							continue
						}

						recipient := &tele.User{ID: s.TelegramID}
						menu := &tele.ReplyMarkup{}
						if s.IsTrusted {
							menu.Inline(
								menu.Row(
									menu.Data("❌ Сегодня пропускаю", "att_set", today+"|absent"),
									menu.Data("🕒 Выбрать пары", "att_part_open", today+"|"),
								),
							)
							msg := fmt.Sprintf(
								"⭐ **Доброе утро (%s)!** Ты отмечен на все пары автоматически.\nЕсли сегодня планы изменились — выбери вариант ниже:",
								now.Format("02.01"),
							)

							silentAfter, _ := database.GetSetting(db, "trusted_silent_after")
							isSilentMode := silentAfter != "" && today >= silentAfter

							if isSilentMode && s.LastMorningMsg != 0 {
								oldMsg := &tele.Message{ID: s.LastMorningMsg, Chat: &tele.Chat{ID: s.TelegramID}}
								if _, err := b.Edit(oldMsg, msg, menu, tele.ModeMarkdown); err == nil {
									editedCount++
									log.Printf("[NOTIFY] %s -> %s (id=%d): тихое обновление [OK]", today, s.FullName, s.TelegramID)
									continue
								}
							}

							if sent, err := b.Send(recipient, msg, menu, tele.ModeMarkdown); err == nil && sent != nil {
								_ = database.UpdateLastMorningMsg(db, s.ID, sent.ID)
								sentCount++
								log.Printf("[NOTIFY] %s -> %s (id=%d): отправлено [OK]", today, s.FullName, s.TelegramID)
							} else {
								errCount++
								log.Printf("[NOTIFY] %s -> %s (id=%d): ошибка доставки: %v", today, s.FullName, s.TelegramID, err)
							}
						} else {
							menu.Inline(
								menu.Row(
									menu.Data("✅ Буду весь день", "att_set", today+"|present"),
									menu.Data("❌ Отсутствую", "att_set", today+"|absent"),
								),
								menu.Row(
									menu.Data("🕒 Выбрать пары", "att_part_open", today+"|"),
								),
							)
							msg := fmt.Sprintf("⏰ **Доброе утро!** Отметь посещаемость на сегодня (%s):", now.Format("02.01"))
							if _, err := b.Send(recipient, msg, menu, tele.ModeMarkdown); err == nil {
								sentCount++
								log.Printf("[NOTIFY] %s -> %s (id=%d): отправлено [OK]", today, s.FullName, s.TelegramID)
							} else {
								errCount++
								log.Printf("[NOTIFY] %s -> %s (id=%d): ошибка доставки: %v", today, s.FullName, s.TelegramID, err)
							}
						}
					}
					log.Printf("[NOTIFY SUMMARY] %s: отправлено=%d, тихо обновлено=%d, ошибок=%d", today, sentCount, editedCount, errCount)
				}
			}

		}
	}()

	log.Println("Бот запущен и ждёт сообщений...")
	// Заглушка HTTP-сервера для бесплатного тарифа Web Service (Render)
	go func() {
		http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("Bot is alive!"))
		})
		log.Printf("HTTP-сервер для healthcheck запущен на порту %s", cfg.HTTPPort)
		_ = http.ListenAndServe(":"+cfg.HTTPPort, nil)
	}()

	b.Start()
}
