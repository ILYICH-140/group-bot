package config

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type SeedStudent struct {
	Name string `json:"name"`
	ID   int64  `json:"id"`
}

type DBConfig struct {
	LocalPath  string
	TursoURL   string
	TursoToken string
}

type Config struct {
	BotToken    string
	ProxyURL    string
	HTTPPort    string
	AdminID     int64
	DeputyID    int64
	AllowGuests bool
	DB          DBConfig
	Students    []SeedStudent
}

func Load() (*Config, error) {
	loadDotEnv(".env")

	token := strings.TrimSpace(os.Getenv("BOT_TOKEN"))
	if token == "" {
		return nil, fmt.Errorf("BOT_TOKEN не задан в окружении")
	}

	adminStr := strings.TrimSpace(os.Getenv("ADMIN_ID"))
	adminID, err := strconv.ParseInt(adminStr, 10, 64)
	if err != nil || adminID == 0 {
		return nil, fmt.Errorf("некорректный ADMIN_ID")
	}

	var deputyID int64
	if depStr := strings.TrimSpace(os.Getenv("DEPUTY_ID")); depStr != "" {
		deputyID, _ = strconv.ParseInt(depStr, 10, 64)
	}

	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8080"
	}

	dbPath := strings.TrimSpace(os.Getenv("DB_PATH"))
	if dbPath == "" {
		dbPath = "bot.db"
	}

	tursoURL := strings.TrimSpace(os.Getenv("TURSO_URL"))
	tursoToken := strings.TrimSpace(os.Getenv("TURSO_TOKEN"))
	if (tursoURL == "") != (tursoToken == "") {
		return nil, fmt.Errorf("TURSO_URL и TURSO_TOKEN должны быть заданы вместе")
	}

	students, err := loadSeedStudents()
	if err != nil {
		return nil, err
	}

	return &Config{
		BotToken:    token,
		ProxyURL:    strings.TrimSpace(os.Getenv("PROXY_URL")),
		HTTPPort:    port,
		AdminID:     adminID,
		DeputyID:    deputyID,
		AllowGuests: strings.TrimSpace(os.Getenv("ALLOW_GUESTS")) == "true",
		DB: DBConfig{
			LocalPath:  dbPath,
			TursoURL:   tursoURL,
			TursoToken: tursoToken,
		},
		Students: students,
	}, nil
}

func loadSeedStudents() ([]SeedStudent, error) {
	var rawData []byte
	var err error

	if envJSON := strings.TrimSpace(os.Getenv("STUDENTS_JSON")); envJSON != "" {
		rawData = []byte(envJSON)
	} else {
		rawData, err = os.ReadFile("students.json")
		if err != nil {
			return nil, nil // В облаке Render список уже сохранён в Turso
		}
	}

	var list []SeedStudent
	if err := json.Unmarshal(rawData, &list); err != nil {
		return nil, fmt.Errorf("ошибка парсинга списка студентов: %w", err)
	}
	return list, nil
}

func loadDotEnv(filename string) {
	file, err := os.Open(filename)
	if err != nil {
		return
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok {
			key := strings.TrimSpace(k)
			val := strings.Trim(strings.TrimSpace(v), `"'`)
			if os.Getenv(key) == "" {
				_ = os.Setenv(key, val)
			}
		}
	}
	_ = scanner.Err()
}
