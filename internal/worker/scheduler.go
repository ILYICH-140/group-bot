package worker

import (
	"context"
	"log/slog"
	"time"

	"group-bot/internal/application"
)

type Scheduler struct {
	svc  *application.Service
	tick time.Duration
	log  *slog.Logger
}

func NewScheduler(svc *application.Service, tick time.Duration, log *slog.Logger) *Scheduler {
	return &Scheduler{svc: svc, tick: tick, log: log}
}

func (w *Scheduler) Run(ctx context.Context) {
	ticker := time.NewTicker(w.tick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if err := w.svc.RunScheduled(ctx, now); err != nil {
				w.log.Error("scheduled tick failed", slog.Any("err", err))
			}
		}
	}
}
