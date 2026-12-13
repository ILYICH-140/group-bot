package config

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	BotToken    string
	DBPath      string
	AdminID     int64
	DeputyID    int64
	AllowGuests bool
	ProxyURL    string
}

func Load(envPath string) (*Config, error) {
	if file, err := os.Open(envPath); err == nil {
		defer file.Close()
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			parts := strings.SplitN(line, "=", 2)
			if len(parts) == 2 {
				os.Setenv(strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]))
			}
		}
		if err := scanner.Err(); err != nil {
			return nil, fmt.Errorf("ошибка чтения файла %s: %w", envPath, err)
		}
	}

	token := os.Getenv("BOT_TOKEN")
	if token == "" {
		return nil, fmt.Errorf("не задан BOT_TOKEN в файле .env")
	}

	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "bot.db"
	}

	adminIDStr := os.Getenv("ADMIN_ID")
	adminID, _ := strconv.ParseInt(adminIDStr, 10, 64)

	deputyID, _ := strconv.ParseInt(os.Getenv("DEPUTY_ID"), 10, 64)

	return &Config{
		BotToken:    token,
		DBPath:      dbPath,
		AdminID:     adminID,
		DeputyID:    deputyID,
		AllowGuests: os.Getenv("ALLOW_GUESTS") == "true",
		ProxyURL:    os.Getenv("PROXY_URL"),
	}, nil
}
