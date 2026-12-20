package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func writeCfg(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadFrom_EnvExpansion(t *testing.T) {
	t.Setenv("BOT_TOKEN", "tok")
	t.Setenv("OWNER_TG_ID", "42")
	t.Setenv("PORT", "10000")
	t.Setenv("DB_PATH", "local.db")
	t.Setenv("TURSO_URL", "")
	t.Setenv("TURSO_TOKEN", "")
	t.Setenv("PROXY_URL", "")

	path := writeCfg(t, `
telegram:
  token: ${BOT_TOKEN}
  owner_id: ${OWNER_TG_ID}
  api_timeout_seconds: 15
  poll_timeout_seconds: 10
  proxy_url: ${PROXY_URL}
http:
  port: ${PORT}
db:
  path: ${DB_PATH}
  turso_url: ${TURSO_URL}
  turso_token: ${TURSO_TOKEN}
cleanup:
  retention_days: 14
  interval_minutes: 60
scheduler:
  tick_seconds: 15
log:
  level: info
  format: text
`)
	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Telegram.Token != "tok" || cfg.Telegram.OwnerID != "42" {
		t.Fatalf("telegram: %+v", cfg.Telegram)
	}
	if cfg.HTTP.Port != "10000" || cfg.DB.Path != "local.db" {
		t.Fatalf("http/db: %+v %+v", cfg.HTTP, cfg.DB)
	}
	if cfg.Cleanup.RetentionDays != 14 || cfg.Scheduler.TickSeconds != 15 {
		t.Fatalf("cleanup/scheduler: %+v %+v", cfg.Cleanup, cfg.Scheduler)
	}
	id, err := cfg.Telegram.OwnerIDInt()
	if err != nil || id != 42 {
		t.Fatalf("owner: %d %v", id, err)
	}
}

func TestLoadFrom_Validation(t *testing.T) {
	// пустой токен
	t.Setenv("BOT_TOKEN", "")
	t.Setenv("OWNER_TG_ID", "42")
	path := writeCfg(t, `
telegram:
  token: ${BOT_TOKEN}
  owner_id: ${OWNER_TG_ID}
  api_timeout_seconds: 15
  poll_timeout_seconds: 10
http:
  port: 8080
db:
  path: local.db
cleanup:
  retention_days: 14
  interval_minutes: 60
scheduler:
  tick_seconds: 15
`)
	_, err := LoadFrom(path)
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("want ErrValidation, got %v", err)
	}
}

func TestLoadFrom_TursoPair(t *testing.T) {
	t.Setenv("BOT_TOKEN", "tok")
	t.Setenv("OWNER_TG_ID", "42")
	path := writeCfg(t, `
telegram:
  token: ${BOT_TOKEN}
  owner_id: ${OWNER_TG_ID}
  api_timeout_seconds: 15
  poll_timeout_seconds: 10
http:
  port: 8080
db:
  path: local.db
  turso_url: libsql://x.turso.io
cleanup:
  retention_days: 14
  interval_minutes: 60
scheduler:
  tick_seconds: 15
`)
	_, err := LoadFrom(path)
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("want ErrValidation for incomplete turso pair, got %v", err)
	}
}
