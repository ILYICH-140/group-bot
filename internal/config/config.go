package config

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Telegram  Telegram  `yaml:"telegram" validate:"required"`
	HTTP      HTTP      `yaml:"http"`
	DB        DB        `yaml:"db" validate:"required"`
	Cleanup   Cleanup   `yaml:"cleanup" validate:"required"`
	Scheduler Scheduler `yaml:"scheduler" validate:"required"`
	Log       Log       `yaml:"log"`
}

type Telegram struct {
	Token              string `yaml:"token" validate:"required"`
	OwnerID            string `yaml:"owner_id" validate:"required"`
	APITimeoutSeconds  int    `yaml:"api_timeout_seconds" validate:"gt=0"`
	PollTimeoutSeconds int    `yaml:"poll_timeout_seconds" validate:"gt=0"`
	ProxyURL           string `yaml:"proxy_url"`
}

func (t Telegram) APITimeout() time.Duration {
	return time.Duration(t.APITimeoutSeconds) * time.Second
}
func (t Telegram) PollTimeout() time.Duration {
	return time.Duration(t.PollTimeoutSeconds) * time.Second
}
func (t Telegram) OwnerIDInt() (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(t.OwnerID), 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid owner_id %q", t.OwnerID)
	}
	return id, nil
}

type HTTP struct {
	Port string `yaml:"port"`
}

type DB struct {
	Path       string `yaml:"path"`
	TursoURL   string `yaml:"turso_url"`
	TursoToken string `yaml:"turso_token"`
}

type Cleanup struct {
	RetentionDays   int `yaml:"retention_days" validate:"gt=0"`
	IntervalMinutes int `yaml:"interval_minutes" validate:"gt=0"`
}

func (c Cleanup) Retention() time.Duration {
	return time.Duration(c.RetentionDays) * 24 * time.Hour
}
func (c Cleanup) Interval() time.Duration {
	return time.Duration(c.IntervalMinutes) * time.Minute
}

type Scheduler struct {
	TickSeconds int `yaml:"tick_seconds" validate:"gt=0"`
}

func (s Scheduler) Tick() time.Duration {
	return time.Duration(s.TickSeconds) * time.Second
}

type Log struct {
	Level  string `yaml:"level"`
	Format string `yaml:"format"`
}
