package telegram

import (
	"context"
	"net/http"
	"net/url"

	"github.com/mymmrac/telego"
	th "github.com/mymmrac/telego/telegohandler"

	"group-bot/internal/config"
)

func NewBot(cfg config.Telegram) (*telego.Bot, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if cfg.ProxyURL != "" {
		u, err := url.Parse(cfg.ProxyURL)
		if err != nil {
			return nil, err
		}
		transport.Proxy = http.ProxyURL(u)
	}
	client := &http.Client{
		Timeout:   cfg.APITimeout(),
		Transport: transport,
	}
	return telego.NewBot(cfg.Token, telego.WithHTTPClient(client))
}

func RunPolling(ctx context.Context, bot *telego.Bot, h *Handler) error {
	updates, err := bot.UpdatesViaLongPolling(ctx, nil)
	if err != nil {
		return err
	}
	bh, err := th.NewBotHandler(bot, updates)
	if err != nil {
		return err
	}
	bh.HandleMessage(h.OnMessage)
	bh.HandleCallbackQuery(h.OnCallback)

	done := make(chan struct{})
	go func() {
		bh.Start()
		close(done)
	}()

	select {
	case <-ctx.Done():
		bh.Stop()
		<-done
		return nil
	case <-done:
		return nil
	}
}
