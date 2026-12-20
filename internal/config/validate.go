package config

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/go-playground/validator/v10"
)

func validate(cfg Config) error {
	v := validator.New(validator.WithRequiredStructEnabled())
	v.RegisterTagNameFunc(func(f reflect.StructField) string {
		return strings.Split(f.Tag.Get("yaml"), ",")[0]
	})

	if err := v.Struct(cfg); err != nil {
		return err
	}

	// Turso: либо оба, либо ни одного.
	u := strings.TrimSpace(cfg.DB.TursoURL)
	t := strings.TrimSpace(cfg.DB.TursoToken)
	if (u == "") != (t == "") {
		return fmt.Errorf("db.turso_url и db.turso_token должны быть заданы вместе")
	}
	if u == "" && strings.TrimSpace(cfg.DB.Path) == "" {
		return fmt.Errorf("нужен либо db.path, либо пара turso_url + turso_token")
	}

	if _, err := cfg.Telegram.OwnerIDInt(); err != nil {
		return err
	}
	return nil
}
