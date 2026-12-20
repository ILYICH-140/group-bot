package worker

import (
	"context"
	"log/slog"
	"time"

	"group-bot/internal/application"
)

type Cleaner struct {
	svc       *application.Service
	retention time.Duration
	interval  time.Duration
	log       *slog.Logger
}

func NewCleaner(svc *application.Service, retention, interval time.Duration, log *slog.Logger) *Cleaner {
	return &Cleaner{svc: svc, retention: retention, interval: interval, log: log}
}

func (w *Cleaner) Run(ctx context.Context) {
	timer := time.NewTimer(time.Minute)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			res, err := w.svc.Cleanup(ctx, w.retention)
			if err != nil {
				w.log.Error("cleanup failed", slog.Any("err", err))
			} else {
				w.log.Info("cleanup done",
					slog.Int64("attendance", res.Attendance),
					slog.Int64("queues", res.Queues),
					slog.Int64("invites", res.Invites),
				)
			}
			timer.Reset(w.interval)
		}
	}
}
