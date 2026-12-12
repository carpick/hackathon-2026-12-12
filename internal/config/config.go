package config

import (
	"fmt"
	"os"
	"strings"
)

type Config struct {
	Port             string
	DBPath           string
	TwelveDataAPIKey string
	EvalToken        string
	LogLevel         string
}

func Load() (Config, error) {
	cfg := Config{
		Port:             envOr("PORT", "8080"),
		DBPath:           envOr("DB_PATH", "./data/alerts.db"),
		TwelveDataAPIKey: os.Getenv("TWELVEDATA_API_KEY"),
		EvalToken:        os.Getenv("EVAL_TOKEN"),
		LogLevel:         envOr("LOG_LEVEL", "info"),
	}
	if cfg.Port == "" {
		return cfg, fmt.Errorf("PORT must not be empty")
	}
	return cfg, nil
}

func envOr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}
