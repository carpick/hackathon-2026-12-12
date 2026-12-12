package twelvedata

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestClientRateLimitJSON200(t *testing.T) {
	var hits atomic.Int32
	start := time.Date(2026, 12, 12, 0, 0, 30, 0, time.UTC)
	clk := &mutableClock{t: start}
	stopAdvance := make(chan struct{})
	defer close(stopAdvance)
	go func() {
		tick := time.NewTicker(5 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-stopAdvance:
				return
			case <-tick.C:
				clk.add(2 * time.Minute)
			}
		}
	}()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		if n == 1 {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"error","code":429,"message":"rate limit exceeded per minute"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok","values":[{"datetime":"2026-12-11","open":"1","high":"1","low":"1","close":"1","volume":"1"}]}`))
	}))
	defer srv.Close()

	c := NewClient("k", WithClock(clk), WithCreditLimit(1000))
	c.baseURL = srv.URL

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := c.DailySeries(ctx, "AAPL", 5, "2026-12-11")
	if err != nil {
		t.Fatal(err)
	}
	if hits.Load() < 2 {
		t.Fatalf("expected retry after 429 body, hits=%d", hits.Load())
	}
}

func TestDailyQuotaNotRetried(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"error","code":429,"message":"You have run out of API credits for the day"}`))
	}))
	defer srv.Close()

	c := NewClient("k", WithCreditLimit(100))
	c.baseURL = srv.URL
	_, err := c.DailySeries(context.Background(), "AAPL", 5, "2026-12-11")
	if err == nil {
		t.Fatal("expected error")
	}
	if hits.Load() != 1 {
		t.Fatalf("daily quota should not retry, hits=%d", hits.Load())
	}
}

func TestErrorJSONNotCached(t *testing.T) {
	c := NewClient("k")
	errBody := []byte(`{"status":"error","code":400,"message":"bad"}`)
	var puts atomic.Int32
	c.cachePut = func(context.Context, string, []byte, time.Time) error {
		puts.Add(1)
		return nil
	}
	_, err := c.getCached(context.Background(), "err-key", func() ([]byte, error) {
		return errBody, nil
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if _, ok := c.mem.Load("err-key", c.clk.Now()); ok {
		t.Fatal("error body cached in memory")
	}
	if puts.Load() != 0 {
		t.Fatal("error body written to persistent cache")
	}
}

func TestCreditCounterWindowReset(t *testing.T) {
	t0 := time.Date(2026, 12, 12, 0, 0, 30, 0, time.UTC)
	clk := &mutableClock{t: t0}
	cc := newCreditCounter(clk, 2)
	if err := cc.Wait(context.Background(), 2); err != nil {
		t.Fatal(err)
	}
	clk.set(t0.Add(61 * time.Second))
	if err := cc.Wait(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
}

func TestCreditCounterConcurrency(t *testing.T) {
	t0 := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	clk := &mutableClock{t: t0}
	cc := newCreditCounter(clk, 2)

	var started atomic.Int32
	var blocked atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			defer cancel()
			if err := cc.Wait(ctx, 1); err != nil {
				blocked.Add(1)
				return
			}
			started.Add(1)
		}()
	}
	wg.Wait()
	if started.Load() != 2 {
		t.Fatalf("want 2 immediate grants, got %d", started.Load())
	}
	if blocked.Load() != 1 {
		t.Fatalf("want 1 blocked waiter, got %d", blocked.Load())
	}
}

type mutableClock struct {
	mu sync.Mutex
	t  time.Time
}

func (m *mutableClock) Now() time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.t
}

func (m *mutableClock) set(t time.Time) {
	m.mu.Lock()
	m.t = t
	m.mu.Unlock()
}

func (m *mutableClock) add(d time.Duration) {
	m.mu.Lock()
	m.t = m.t.Add(d)
	m.mu.Unlock()
}

func TestSingleflightDedup(t *testing.T) {
	var calls atomic.Int32
	c := NewClient("k")
	ch := make(chan []byte, 2)
	for i := 0; i < 2; i++ {
		go func() {
			b, err := c.getCached(context.Background(), "k1", func() ([]byte, error) {
				calls.Add(1)
				time.Sleep(30 * time.Millisecond)
				return []byte(`{"status":"ok"}`), nil
			})
			if err != nil {
				t.Error(err)
				ch <- nil
				return
			}
			ch <- b
		}()
	}
	<-ch
	<-ch
	if calls.Load() != 1 {
		t.Fatalf("want 1 upstream call, got %d", calls.Load())
	}
}

func TestParseTimeSeriesOldestFirst(t *testing.T) {
	raw := []byte(`{"status":"ok","values":[{"datetime":"2026-12-11","close":"2"},{"datetime":"2026-12-10","close":"1"}]}`)
	cs, err := parseTimeSeries(raw, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 2 || cs[0].Datetime != "2026-12-10" || cs[1].Close != 2 {
		t.Fatalf("%+v", cs)
	}
}

func TestParseTimeSeriesFiltersLastClosed(t *testing.T) {
	raw := []byte(`{"status":"ok","values":[{"datetime":"2026-12-12","close":"9"},{"datetime":"2026-12-11","close":"2"}]}`)
	cs, err := parseTimeSeries(raw, "2026-12-11")
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 1 || cs[0].Datetime != "2026-12-11" {
		t.Fatalf("%+v", cs)
	}
}

func TestRateLimitedJSONDetect(t *testing.T) {
	if !perMinuteRateLimitJSON([]byte(`{"code":429,"status":"error"}`)) {
		t.Fatal("expected true")
	}
	if perMinuteRateLimitJSON([]byte(`{"status":"error","message":"You have run out of API credits for the day"}`)) {
		t.Fatal("expected false for daily quota")
	}
	var ok struct {
		Status string `json:"status"`
	}
	_ = json.Unmarshal([]byte(`{"status":"ok"}`), &ok)
	if perMinuteRateLimitJSON([]byte(`{"status":"ok"}`)) {
		t.Fatal("expected false")
	}
}

func TestWaitNextUTCMinuteWindowMath(t *testing.T) {
	start := time.Date(2026, 12, 12, 0, 0, 45, 0, time.UTC)
	clk := &mutableClock{t: start}
	cc := newCreditCounter(clk, 1)
	if err := cc.Wait(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- cc.Wait(ctx, 1) }()
	time.Sleep(20 * time.Millisecond)
	if clk.Now().Before(start.Add(15 * time.Second)) {
		clk.set(start.Add(16 * time.Second))
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("second wait should unblock next minute: %v", err)
		}
	case <-time.After(800 * time.Millisecond):
		t.Fatal("timed out waiting for credit window rollover")
	}
}
