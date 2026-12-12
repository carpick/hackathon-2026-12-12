package twelvedata

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

type fixedClock struct{ t time.Time }

func (f fixedClock) Now() time.Time { return f.t.UTC() }

func TestClientRateLimitJSON200(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		if n == 1 {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"error","code":429,"message":"rate limit"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok","values":[{"datetime":"2026-12-11","open":"1","high":"1","low":"1","close":"1","volume":"1"}]}`))
	}))
	defer srv.Close()

	start := time.Date(2026, 12, 12, 0, 0, 30, 0, time.UTC)
	clk := fixedClock{t: start}
	c := NewClient("k", WithClock(clk))
	c.baseURL = srv.URL
	c.creditLimit = 1000

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, err := c.DailySeries(ctx, "AAPL", 5, "2026-12-11")
	if err != nil {
		t.Fatal(err)
	}
	if hits.Load() < 2 {
		t.Fatalf("expected retry after 429 body, hits=%d", hits.Load())
	}
}

func TestCreditCounterWindowReset(t *testing.T) {
	t0 := time.Date(2026, 12, 12, 0, 0, 30, 0, time.UTC)
	clk := &mutableClock{t: t0}
	cc := newCreditCounter(clk, 2)
	if err := cc.Wait(context.Background(), 2); err != nil {
		t.Fatal(err)
	}
	cc.Spend(2)
	clk.t = t0.Add(61 * time.Second)
	if err := cc.Wait(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
}

type mutableClock struct{ t time.Time }

func (m *mutableClock) Now() time.Time { return m.t }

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
	cs, err := parseTimeSeries(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 2 || cs[0].Datetime != "2026-12-10" || cs[1].Close != 2 {
		t.Fatalf("%+v", cs)
	}
}

func TestRateLimitedJSONDetect(t *testing.T) {
	if !rateLimitedJSON([]byte(`{"code":429,"status":"error"}`)) {
		t.Fatal("expected true")
	}
	var ok struct {
		Status string `json:"status"`
	}
	_ = json.Unmarshal([]byte(`{"status":"ok"}`), &ok)
	if rateLimitedJSON([]byte(`{"status":"ok"}`)) {
		t.Fatal("expected false")
	}
}
