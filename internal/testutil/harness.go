package testutil

import (
	"io"
	"log/slog"
	"net/http/httptest"
	"path/filepath"
	"testing"

	alertctrl "github.com/carpick/hackathon-2026-12-12/app/alert/controller"
	alertrepo "github.com/carpick/hackathon-2026-12-12/app/alert/repository"
	alertsvc "github.com/carpick/hackathon-2026-12-12/app/alert/service"
	rulectl "github.com/carpick/hackathon-2026-12-12/app/rule/controller"
	rulerepo "github.com/carpick/hackathon-2026-12-12/app/rule/repository"
	rulesvc "github.com/carpick/hackathon-2026-12-12/app/rule/service"
	"github.com/carpick/hackathon-2026-12-12/internal/config"
	"github.com/carpick/hackathon-2026-12-12/internal/server"
	"github.com/carpick/hackathon-2026-12-12/internal/storage"
)

type Harness struct {
	DB      *storage.DB
	Server  *httptest.Server
	EvalTok string
}

func NewHarness(t *testing.T) *Harness {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	db, err := storage.Open(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	const evalTok = "test-eval-token"
	cfg := config.Config{EvalToken: evalTok}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ruleRepo := rulerepo.New(db.Writer, db.Reader)
	alertRepo := alertrepo.New(db.Writer, db.Reader)
	deps := server.Deps{
		Rule:  rulectl.New(rulesvc.New(ruleRepo)),
		Alert: alertctrl.New(alertsvc.New(alertRepo)),
	}
	router := server.NewRouter(cfg, log, deps)
	ts := httptest.NewServer(router)
	t.Cleanup(ts.Close)
	return &Harness{DB: db, Server: ts, EvalTok: evalTok}
}
