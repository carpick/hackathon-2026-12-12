package worker_test

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	alertrepo "github.com/carpick/hackathon-2026-12-12/app/alert/repository"
	dailyrepo "github.com/carpick/hackathon-2026-12-12/app/daily/repository"
	"github.com/carpick/hackathon-2026-12-12/app/daily/worker"
	"github.com/carpick/hackathon-2026-12-12/app/indicators"
	"github.com/carpick/hackathon-2026-12-12/internal/ids"
	"github.com/carpick/hackathon-2026-12-12/internal/storage"
	"github.com/carpick/hackathon-2026-12-12/internal/twelvedata"
)

type countMarket struct {
	mu    sync.Mutex
	calls map[string]int
}

func (m *countMarket) DailySeries(context.Context, string, int, string) ([]indicators.Candle, error) {
	m.inc("daily")
	return []indicators.Candle{
		{Datetime: "2026-12-10", Close: 50, Open: 50, High: 50, Low: 50, Volume: 1},
		{Datetime: "2026-12-11", Close: 55, Open: 55, High: 55, Low: 55, Volume: 1},
	}, nil
}

func (m *countMarket) ResolveField(context.Context, string, string) (float64, bool, error) {
	m.inc("field")
	return 1.5, true, nil
}

func (m *countMarket) FetchNews(context.Context, string) ([]twelvedata.Article, error) {
	m.inc("news")
	return []twelvedata.Article{{
		Key: "art-1", Title: "Hello world", Summary: "Alpha beta", PublishedAt: time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC),
	}}, nil
}

func (m *countMarket) NewsDisabled() bool { return false }

func (m *countMarket) inc(k string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.calls == nil {
		m.calls = map[string]int{}
	}
	m.calls[k]++
}

func (m *countMarket) get(k string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.calls[k]
}

func openTestDB(t *testing.T) (*sql.DB, string) {
	t.Helper()
	dir := t.TempDir()
	db, err := storage.Open(dir + "/test.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db.Writer, dir + "/test.db"
}

func seedRules(t *testing.T, db *sql.DB, n int, mode, condition string) {
	t.Helper()
	for i := 0; i < n; i++ {
		rid := fmt.Sprintf("rule-%04d", i)
		uid := fmt.Sprintf("user-%04d", i)
		_, err := db.Exec(`INSERT INTO rules (rule_id, user_id, name, symbols_json, condition_json, mode, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?)`,
			rid, uid, "r", `["AAPL"]`, condition, mode, time.Now().UTC().Format(time.RFC3339))
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestSchedulerDedupAcrossUsers(t *testing.T) {
	db, _ := openTestDB(t)
	cond := `{"left":{"field":"earnings.earnings.0.surprise_prc"},"op":"gt","right":{"value":0}}`
	seedRules(t, db, 250, "daily", cond)

	market := &countMarket{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	w := worker.New(log, db, dailyrepo.New(db, db), alertrepo.New(db, db), market, worker.Config{
		PollInterval: time.Second,
		Now:          func() time.Time { return time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC) },
	})
	if err := w.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if market.get("daily") != 1 {
		t.Fatalf("daily fetches want 1 got %d", market.get("daily"))
	}
	if market.get("field") != 1 {
		t.Fatalf("field fetches want 1 got %d", market.get("field"))
	}
}

func TestNewsDedupAndRestart(t *testing.T) {
	db, path := openTestDB(t)
	_, err := db.Exec(`INSERT INTO rules (rule_id, user_id, name, symbols_json, condition_json, mode, created_at)
VALUES ('r1','u1','news', '["AAPL"]', '{"news":{}}', 'news', ?)`, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	market := &countMarket{}
	now := func() time.Time { return time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC) }
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	w := worker.New(log, db, dailyrepo.New(db, db), alertrepo.New(db, db), market, worker.Config{Now: now})
	if err := w.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM alerts WHERE rule_id='r1'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("want 1 alert got %d", n)
	}
	var alertID string
	if err := db.QueryRow(`SELECT alert_id FROM alerts WHERE rule_id='r1'`).Scan(&alertID); err != nil {
		t.Fatal(err)
	}
	wantID := ids.NewsAlertID("r1", "AAPL", "art-1")
	if alertID != wantID {
		t.Fatalf("alert id got %s want %s", alertID, wantID)
	}
	if err := w.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM alerts WHERE rule_id='r1'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("after second tick want 1 alert got %d", n)
	}
	_ = db.Close()

	db2, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db2.Close()
	w2 := worker.New(log, db2.Writer, dailyrepo.New(db2.Writer, db2.Reader), alertrepo.New(db2.Writer, db2.Reader), market, worker.Config{Now: now})
	if err := w2.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := db2.Writer.QueryRow(`SELECT COUNT(*) FROM alerts WHERE rule_id='r1'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("after reopen want 1 alert got %d", n)
	}
}

func TestNewsContainsFilter(t *testing.T) {
	db, _ := openTestDB(t)
	cond := `{"news":{"contains":"alpha"}}`
	_, err := db.Exec(`INSERT INTO rules (rule_id, user_id, name, symbols_json, condition_json, mode, created_at)
VALUES ('r2','u1','news-filter', '["AAPL"]', ?, 'news', ?)`, cond, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	market := &countMarket{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	w := worker.New(log, db, dailyrepo.New(db, db), alertrepo.New(db, db), market, worker.Config{
		Now: func() time.Time { return time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC) },
	})
	if err := w.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM alerts WHERE rule_id='r2'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("contains filter should match summary got %d alerts", n)
	}
}

func TestClientCreditBudgetWaitsOn429(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		if n == 1 {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"error","code":429,"message":"rate limit"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"meta":{"symbol":"AAPL"},"earnings":[{"surprise_prc":1}],"status":"ok"}`))
	}))
	defer srv.Close()

	start := time.Date(2026, 12, 12, 0, 0, 30, 0, time.UTC)
	clk := &mutableClock{t: start}
	go func() {
		time.Sleep(20 * time.Millisecond)
		clk.advance(31 * time.Second)
	}()
	c := twelvedata.NewClient("k", twelvedata.WithClock(clk), twelvedata.WithCreditLimit(610), twelvedata.WithBaseURL(srv.URL))
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, ok, err := c.ResolveField(ctx, "AAPL", "earnings.earnings.0.surprise_prc")
	if err != nil {
		t.Fatal(err)
	}
	if !ok || hits.Load() < 2 {
		t.Fatalf("expected retry after 429, ok=%v hits=%d", ok, hits.Load())
	}
}

type mutableClock struct {
	mu sync.Mutex
	t  time.Time
}

func (m *mutableClock) Now() time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.t.UTC()
}

func (m *mutableClock) advance(d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.t = m.t.Add(d)
}
