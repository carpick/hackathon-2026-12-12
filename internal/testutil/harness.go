package testutil

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	alertctrl "github.com/carpick/hackathon-2026-12-12/app/alert/controller"
	alertrepo "github.com/carpick/hackathon-2026-12-12/app/alert/repository"
	alertsvc "github.com/carpick/hackathon-2026-12-12/app/alert/service"
	rulectl "github.com/carpick/hackathon-2026-12-12/app/rule/controller"
	rulerepo "github.com/carpick/hackathon-2026-12-12/app/rule/repository"
	rulesvc "github.com/carpick/hackathon-2026-12-12/app/rule/service"
	"github.com/carpick/hackathon-2026-12-12/app/stream"
	streamctrl "github.com/carpick/hackathon-2026-12-12/app/stream/controller"
	streamrepo "github.com/carpick/hackathon-2026-12-12/app/stream/repository"
	"github.com/carpick/hackathon-2026-12-12/internal/config"
	"github.com/carpick/hackathon-2026-12-12/internal/server"
	"github.com/carpick/hackathon-2026-12-12/internal/storage"
	"github.com/carpick/hackathon-2026-12-12/internal/twelvedata"
)

type Harness struct {
	DB        *storage.DB
	Server    *httptest.Server
	Stream    *stream.Service
	StateRepo *streamrepo.Repository

	closeStream func()
	closeServer func()
	once        sync.Once
}

func NewHarness(t testing.TB) *Harness {
	t.Helper()
	dir := t.TempDir()
	return NewHarnessAt(t, filepath.Join(dir, "test.db"))
}

func NewHarnessAt(t testing.TB, dbPath string) *Harness {
	t.Helper()
	db, err := storage.Open(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	return newHarnessWithDB(t, db, true)
}

func ReopenHarnessAt(t testing.TB, dbPath string) *Harness {
	t.Helper()
	db, err := storage.Open(dbPath)
	if err != nil {
		t.Fatalf("reopen db: %v", err)
	}
	return newHarnessWithDB(t, db, true)
}

func newHarnessWithDB(t testing.TB, db *storage.DB, withMarket bool) *Harness {
	t.Helper()
	cfg := config.Config{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ruleRepo := rulerepo.New(db.Writer, db.Reader)
	alertRepo := alertrepo.New(db.Writer, db.Reader)

	ruleSvc := rulesvc.New(ruleRepo)
	fixturePath := filepath.Join("..", "..", "evals", "public_candles.json")
	if fx, err := twelvedata.NewFixtureClient(fixturePath); withMarket && err == nil {
		ref := time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC)
		ruleSvc.SetBacktest(fx, func() time.Time { return ref })
	}

	stateRepo := streamrepo.New(db.Writer, db.Reader)
	streamSvc := stream.NewService(log, stateRepo, alertRepo, ruleRepo)
	if err := streamSvc.Bootstrap(context.Background()); err != nil {
		t.Fatalf("bootstrap stream: %v", err)
	}
	h := &Harness{
		DB: db, Stream: streamSvc, StateRepo: stateRepo,
		closeStream: streamSvc.Close,
	}
	t.Cleanup(h.shutdown)
	deps := server.Deps{
		Rule:   rulectl.New(log, ruleSvc, ruleRepo, streamSvc),
		Alert:  alertctrl.New(alertsvc.New(alertRepo)),
		Stream: streamctrl.New(streamSvc),
	}
	router := server.NewRouter(cfg, log, deps)
	ts := httptest.NewServer(router)
	h.Server = ts
	h.closeServer = ts.Close
	return h
}

func (h *Harness) CloseServer() {
	h.shutdown()
}

func (h *Harness) shutdown() {
	h.once.Do(func() {
		if h.closeServer != nil {
			h.closeServer()
		}
		if h.closeStream != nil {
			h.closeStream()
		}
		if h.DB != nil {
			_ = h.DB.Close()
		}
	})
}

// NewHarnessWithoutMarket mirrors `serve` started without TWELVEDATA_API_KEY:
// no market client is wired into backtest.
func NewHarnessWithoutMarket(t testing.TB) *Harness {
	t.Helper()
	db, err := storage.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	return newHarnessWithDB(t, db, false)
}
