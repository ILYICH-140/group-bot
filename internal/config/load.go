package config

import (
	"fmt"
	"os"

	"github.com/goccy/go-yaml"
	"github.com/joho/godotenv"
)

const defaultPath = "configs/config.yml"

func Load() (Config, error) {
	return LoadFrom(defaultPath)
}

func LoadFrom(path string) (Config, error) {
	_ = godotenv.Load(".env")

	raw, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("%w: %w", ErrReadFile, err)
	}

	var tree map[string]any
	if err := yaml.Unmarshal(raw, &tree); err != nil {
		return Config{}, fmt.Errorf("%w: %w", ErrParseYAML, err)
	}

	expand(tree)

	expanded, err := yaml.Marshal(tree)
	if err != nil {
		return Config{}, fmt.Errorf("%w: %w", ErrParseYAML, err)
	}

	var cfg Config
	if err := yaml.Unmarshal(expanded, &cfg); err != nil {
		return Config{}, fmt.Errorf("%w: %w", ErrParseYAML, err)
	}

	if err := validate(cfg); err != nil {
		return Config{}, fmt.Errorf("%w: %w", ErrValidation, err)
	}
	return cfg, nil
}

func expand(node map[string]any) {
	for k, v := range node {
		switch val := v.(type) {
		case string:
			node[k] = os.ExpandEnv(val)
		case map[string]any:
			expand(val)
		case []any:
			for i, item := range val {
				switch x := item.(type) {
				case string:
					val[i] = os.ExpandEnv(x)
				case map[string]any:
					expand(x)
				}
			}
		}
	}
}
