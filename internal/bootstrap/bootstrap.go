package bootstrap

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"

	"group-bot/internal/application"
	"group-bot/internal/config"
	"group-bot/internal/delivery/telegram"
	"group-bot/internal/infrastructure/persistence/turso"
	"group-bot/internal/worker"
)

func Run(ctx context.Context) error {
	ctx, cancel := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ownerID, err := cfg.Telegram.OwnerIDInt()
	if err != nil {
		return err
	}

	log := newLogger(cfg.Log)

	db, err := turso.Open(ctx, turso.Config{
		LocalPath:  cfg.DB.Path,
		TursoURL:   cfg.DB.TursoURL,
		TursoToken: cfg.DB.TursoToken,
	})
	if err != nil {
		return err
	}
	defer func() {
		if err := db.Close(); err != nil {
			log.Warn("close db", slog.Any("err", err))
		}
	}()

	bot, err := telegram.NewBot(cfg.Telegram)
	if err != nil {
		return err
	}
	me, err := bot.GetMe(ctx)
	if err != nil {
		return err
	}
	log.Info("telegram authorized", slog.String("username", me.Username))

	messenger := telegram.NewMessenger(bot)

	svc := application.New(application.Deps{
		Groups:     turso.NewGroupRepo(db),
		Students:   turso.NewStudentRepo(db),
		Invites:    turso.NewInviteRepo(db),
		Queues:     turso.NewQueueRepo(db),
		Entries:    turso.NewEntryRepo(db),
		Attendance: turso.NewAttendanceRepo(db),
		Settings:   turso.NewSettingsRepo(db),
		Notifier:   messenger,
		Messenger:  messenger,
		Codes:      newCodeGen(),
		OwnerID:    ownerID,
		Morning:    messenger,
	})

	handler := telegram.NewHandler(bot, svc, ownerID, me.Username)

	// HTTP healthcheck
	port := cfg.HTTP.Port
	if port == "" {
		port = "8080"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("Bot is alive!"))
	})
	mux.HandleFunc("/ready", func(w http.ResponseWriter, r *http.Request) {
		if err := db.PingContext(r.Context()); err != nil {
			http.Error(w, "db unavailable", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ready"))
	})
	srv := &http.Server{Addr: ":" + port, Handler: mux}
	go func() {
		log.Info("http server started", slog.String("port", port))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("http server failed", slog.Any("err", err))
		}
	}()

	cleaner := worker.NewCleaner(svc, cfg.Cleanup.Retention(), cfg.Cleanup.Interval(), log)
	scheduler := worker.NewScheduler(svc, cfg.Scheduler.Tick(), log)

	g, ctx := errgroup.WithContext(ctx)
	g.Go(func() error { return telegram.RunPolling(ctx, bot, handler) })
	g.Go(func() error { cleaner.Run(ctx); return nil })
	g.Go(func() error { scheduler.Run(ctx); return nil })
	g.Go(func() error {
		<-ctx.Done()
		shCtx, cancelSh := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancelSh()
		_ = srv.Shutdown(shCtx)
		return nil
	})

	return g.Wait()
}

func newLogger(cfg config.Log) *slog.Logger {
	level := slog.LevelInfo
	switch cfg.Level {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}
	opts := &slog.HandlerOptions{Level: level}
	var h slog.Handler
	if cfg.Format == "json" {
		h = slog.NewJSONHandler(os.Stdout, opts)
	} else {
		h = slog.NewTextHandler(os.Stdout, opts)
	}
	return slog.New(h)
}

func newCodeGen() application.InviteCodeGen {
	return codeGen{}
}

type codeGen struct{}

func (codeGen) NewCode() (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b), nil
}
