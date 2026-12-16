package config

import (
	"os"
	"path/filepath"
	"testing"
)

func clearConfigEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{
		"BOT_TOKEN", "ADMIN_ID", "DEPUTY_ID", "ALLOW_GUESTS", "PORT",
		"DB_PATH", "TURSO_URL", "TURSO_TOKEN", "PROXY_URL", "STUDENTS_JSON",
	} {
		t.Setenv(k, "")
	}
}

func TestLoadMinimal(t *testing.T) {
	clearConfigEnv(t)
	t.Chdir(t.TempDir())

	t.Setenv("BOT_TOKEN", " token ")
	t.Setenv("ADMIN_ID", " 42 ")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.BotToken != "token" {
		t.Fatalf("BotToken=%q", cfg.BotToken)
	}
	if cfg.AdminID != 42 {
		t.Fatalf("AdminID=%d", cfg.AdminID)
	}
	if cfg.HTTPPort != "8080" {
		t.Fatalf("HTTPPort=%q", cfg.HTTPPort)
	}
	if cfg.DB.LocalPath != "bot.db" {
		t.Fatalf("DBPath=%q", cfg.DB.LocalPath)
	}
	if cfg.DB.TursoURL != "" || cfg.DB.TursoToken != "" {
		t.Fatalf("turso must be empty: %+v", cfg.DB)
	}
	if cfg.AllowGuests || cfg.DeputyID != 0 {
		t.Fatalf("unexpected flags: %+v", cfg)
	}
	if len(cfg.Students) != 0 {
		t.Fatalf("students=%v", cfg.Students)
	}
}

func TestLoadValidation(t *testing.T) {
	t.Run("missing token", func(t *testing.T) {
		clearConfigEnv(t)
		t.Chdir(t.TempDir())
		t.Setenv("ADMIN_ID", "42")
		if _, err := Load(); err == nil {
			t.Fatal("expected error")
		}
	})

	t.Run("bad admin id", func(t *testing.T) {
		clearConfigEnv(t)
		t.Chdir(t.TempDir())
		t.Setenv("BOT_TOKEN", "tok")
		t.Setenv("ADMIN_ID", "abc")
		if _, err := Load(); err == nil {
			t.Fatal("expected error")
		}
	})

	t.Run("zero admin id", func(t *testing.T) {
		clearConfigEnv(t)
		t.Chdir(t.TempDir())
		t.Setenv("BOT_TOKEN", "tok")
		t.Setenv("ADMIN_ID", "0")
		if _, err := Load(); err == nil {
			t.Fatal("expected error")
		}
	})

	t.Run("turso url only", func(t *testing.T) {
		clearConfigEnv(t)
		t.Chdir(t.TempDir())
		t.Setenv("BOT_TOKEN", "tok")
		t.Setenv("ADMIN_ID", "42")
		t.Setenv("TURSO_URL", "libsql://example.turso.io")
		if _, err := Load(); err == nil {
			t.Fatal("expected error for incomplete turso pair")
		}
	})

	t.Run("turso token only", func(t *testing.T) {
		clearConfigEnv(t)
		t.Chdir(t.TempDir())
		t.Setenv("BOT_TOKEN", "tok")
		t.Setenv("ADMIN_ID", "42")
		t.Setenv("TURSO_TOKEN", "secret")
		if _, err := Load(); err == nil {
			t.Fatal("expected error for incomplete turso pair")
		}
	})
}

func TestLoadOptionsAndStudentsJSON(t *testing.T) {
	clearConfigEnv(t)
	t.Chdir(t.TempDir())

	t.Setenv("BOT_TOKEN", "tok")
	t.Setenv("ADMIN_ID", "1")
	t.Setenv("DEPUTY_ID", "2")
	t.Setenv("ALLOW_GUESTS", "true")
	t.Setenv("PORT", "10000")
	t.Setenv("DB_PATH", " local.db ")
	t.Setenv("TURSO_URL", " libsql://db ")
	t.Setenv("TURSO_TOKEN", " secret ")
	t.Setenv("PROXY_URL", " http://proxy ")
	t.Setenv("STUDENTS_JSON", `[{"name":"A","id":10}]`)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.HTTPPort != "10000" || cfg.DB.LocalPath != "local.db" {
		t.Fatalf("unexpected: %+v", cfg)
	}
	if cfg.DB.TursoURL != "libsql://db" || cfg.DB.TursoToken != "secret" {
		t.Fatalf("turso not trimmed: %+v", cfg.DB)
	}
	if cfg.ProxyURL != "http://proxy" {
		t.Fatalf("proxy=%q", cfg.ProxyURL)
	}
	if !cfg.AllowGuests || cfg.DeputyID != 2 {
		t.Fatalf("flags: %+v", cfg)
	}
	if len(cfg.Students) != 1 || cfg.Students[0].Name != "A" || cfg.Students[0].ID != 10 {
		t.Fatalf("students=%+v", cfg.Students)
	}
}

func TestLoadStudentsInvalidJSON(t *testing.T) {
	clearConfigEnv(t)
	t.Chdir(t.TempDir())
	t.Setenv("BOT_TOKEN", "tok")
	t.Setenv("ADMIN_ID", "1")
	t.Setenv("STUDENTS_JSON", "{bad")

	if _, err := Load(); err == nil {
		t.Fatal("expected parse error")
	}
}

func TestLoadSeedStudentsFileAndPriority(t *testing.T) {
	clearConfigEnv(t)
	t.Chdir(t.TempDir())

	t.Setenv("BOT_TOKEN", "tok")
	t.Setenv("ADMIN_ID", "1")

	if err := os.WriteFile("students.json", []byte(`[{"name":"File Student","id":55}]`), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.Students) != 1 || cfg.Students[0].Name != "File Student" {
		t.Fatalf("file students=%+v", cfg.Students)
	}

	t.Setenv("STUDENTS_JSON", `[{"name":"Env Student","id":66}]`)
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load env: %v", err)
	}
	if len(cfg.Students) != 1 || cfg.Students[0].Name != "Env Student" {
		t.Fatalf("env students=%+v", cfg.Students)
	}

	_ = os.Remove("students.json")
	t.Setenv("STUDENTS_JSON", "")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load empty: %v", err)
	}
	if len(cfg.Students) != 0 {
		t.Fatalf("expected no students, got %+v", cfg.Students)
	}
}

func TestLoadDotEnv(t *testing.T) {
	const key = "GROUP_BOT_DOTENV_TEST_KEY"
	const existingKey = "GROUP_BOT_DOTENV_TEST_EXISTING"

	_ = os.Unsetenv(key)
	t.Cleanup(func() { _ = os.Unsetenv(key) })
	t.Setenv(existingKey, "old")

	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	content := "# comment\n\n" + key + "=\"hello world\"\n" + existingKey + "=new\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	loadDotEnv(path)

	if got := os.Getenv(key); got != "hello world" {
		t.Fatalf("%s=%q", key, got)
	}
	if got := os.Getenv(existingKey); got != "old" {
		t.Fatalf("existing env overwritten: %q", got)
	}

	// отсутствующий файл не должен паниковать
	loadDotEnv(filepath.Join(dir, "missing.env"))
}
