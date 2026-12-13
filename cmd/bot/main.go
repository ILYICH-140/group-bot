package main

import (
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"group-bot/internal/config"
	"group-bot/internal/database"
	"group-bot/internal/handlers"

	tele "gopkg.in/telebot.v3"
)

func main() {
	cfg, err := config.Load(".env")
	if err != nil {
		log.Fatalf("Ошибка конфигурации: %v", err)
	}

	db, err := database.InitDB(cfg.DBPath)
	if err != nil {
		log.Fatalf("Ошибка базы данных: %v", err)
	}
	defer db.Close()

	// Загружаем список из 31 студента группы в БД
	if err := database.SeedStudents(db, cfg.AdminID, cfg.DeputyID); err != nil {
		log.Fatalf("Ошибка загрузки списка группы: %v", err)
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

		log.Printf("[CALLBACK] user=%d unique=%q data=%q", c.Sender().ID, unique, payload)

		if strings.HasPrefix(unique, "adm_") {
			return h.HandleAdminCallback(c)
		}
		if strings.HasPrefix(unique, "q_") {
			return h.HandleQueueCallback(c)
		}
		if strings.HasPrefix(unique, "rate_") {
			return h.HandleRatingCallback(c)
		}
		return h.HandleAttendanceCallback(c)
	})

	// Фоновый воркер для автоматического открытия очередей по таймеру
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			nowStr := time.Now().Format("2006-01-02 15:04")
			readyQueues, err := database.GetQueuesReadyToOpen(db, nowStr)
			if err != nil {
				continue
			}
			for _, q := range readyQueues {
				_ = database.MarkQueueOpened(db, q.ID)
				q.IsOpen = true
				q.OpenAt = ""
				_ = h.RefreshTopicQueueMessage(b, &q)
			}
		}
	}()

	log.Println("Бот запущен и ждёт сообщений...")
	// Заглушка HTTP-сервера для бесплатного тарифа Web Service (Render)
	go func() {
		port := os.Getenv("PORT")
		if port == "" {
			port = "8080"
		}
		http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("Bot is alive!"))
		})
		log.Printf("HTTP-сервер для healthcheck запущен на порту %s", port)
		_ = http.ListenAndServe(":"+port, nil)
	}()

	b.Start()
}
