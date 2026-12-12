package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port                  string
	DBPath                string
	TwelveDataAPIKey      string
	TwelveDataCreditLimit int
	TwelveDataNewsPath    string
	WorkerPollInterval    time.Duration
	EvalToken             string
	LogLevel              string
}

func Load() (Config, error) {
	cfg := Config{
		Port:                  envOr("PORT", "8080"),
		DBPath:                envOr("DB_PATH", "./data/alerts.db"),
		TwelveDataAPIKey:      firstEnv("TWELVEDATA_API_KEY", "TWELVE_DATA_API_KEY"),
		TwelveDataCreditLimit: envIntOr("TWELVEDATA_CREDIT_LIMIT", 610),
		TwelveDataNewsPath:    envOr("TWELVEDATA_NEWS_PATH", "/news"),
		WorkerPollInterval:    envDurationOr("WORKER_POLL_INTERVAL", 15*time.Second),
		EvalToken:             os.Getenv("EVAL_TOKEN"),
		LogLevel:              envOr("LOG_LEVEL", "info"),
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

func envDurationOr(key string, def time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return def
	}
	return d
}

func envIntOr(key string, def int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return def
	}
	return n
}

func firstEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}
