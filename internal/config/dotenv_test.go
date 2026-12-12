package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDotEnv(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	content := `# comment
PORT=9090

TWELVEDATA_API_KEY=secret-from-file # inline comment
export LOG_LEVEL="warn"
TWELVEDATA_NEWS_PATH='/v2/news'
DB_PATH=from-file.db
EMPTY_VALUE=
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	// Real environment wins over the file.
	t.Setenv("DB_PATH", "from-env.db")
	for _, k := range []string{"PORT", "TWELVEDATA_API_KEY", "LOG_LEVEL", "TWELVEDATA_NEWS_PATH", "EMPTY_VALUE"} {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}

	if err := LoadDotEnv(path); err != nil {
		t.Fatalf("LoadDotEnv: %v", err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != "9090" {
		t.Errorf("Port = %q", cfg.Port)
	}
	if cfg.TwelveDataAPIKey != "secret-from-file" {
		t.Errorf("TwelveDataAPIKey = %q", cfg.TwelveDataAPIKey)
	}
	if cfg.LogLevel != "warn" {
		t.Errorf("LogLevel = %q", cfg.LogLevel)
	}
	if cfg.TwelveDataNewsPath != "/v2/news" {
		t.Errorf("TwelveDataNewsPath = %q", cfg.TwelveDataNewsPath)
	}
	if cfg.DBPath != "from-env.db" {
		t.Errorf("DBPath = %q, environment must win over .env", cfg.DBPath)
	}
	if v, ok := os.LookupEnv("EMPTY_VALUE"); !ok || v != "" {
		t.Errorf("EMPTY_VALUE = %q, %v", v, ok)
	}
}

func TestLoadDotEnvMissingFile(t *testing.T) {
	if err := LoadDotEnv(filepath.Join(t.TempDir(), "absent.env")); err != nil {
		t.Fatalf("missing file must be ignored: %v", err)
	}
}

func TestLoadDotEnvMalformed(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("NOT_A_PAIR\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := LoadDotEnv(path); err == nil {
		t.Fatal("expected error for line without '='")
	}
}
