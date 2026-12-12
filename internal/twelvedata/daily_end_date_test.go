package twelvedata

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Twelve Data excludes a date-only end_date for US equities, so the request
// must cover the whole lastClosed day or every stock window shifts one session
// into the past (#32).
func TestDailySeriesEndDateCoversLastClosedDay(t *testing.T) {
	var gotEndDate string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotEndDate = r.URL.Query().Get("end_date")
		_, _ = w.Write([]byte(`{"status":"ok","values":[
			{"datetime":"2026-12-11","open":"1","high":"1","low":"1","close":"3","volume":"1"},
			{"datetime":"2026-12-10","open":"1","high":"1","low":"1","close":"2","volume":"1"}
		]}`))
	}))
	defer srv.Close()

	c := NewClient("k", WithCreditLimit(1000))
	c.baseURL = srv.URL
	candles, err := c.DailySeries(context.Background(), "MSFT", 2, "2026-12-11")
	if err != nil {
		t.Fatal(err)
	}
	if gotEndDate != "2026-12-11 23:59:59" {
		t.Fatalf("end_date = %q, want the full lastClosed day", gotEndDate)
	}
	if len(candles) != 2 || candles[len(candles)-1].Datetime != "2026-12-11" {
		t.Fatalf("candles = %+v, want lastClosed bar last", candles)
	}
}

func TestDailySeriesCacheKeyChangedWithEndDateFix(t *testing.T) {
	// A persistent cache filled before the fix holds series that end one session
	// early under the old key; the new key must not reuse them.
	old := cacheKey("time_series", "MSFT", "1day", "2026-12-11", 71)
	stale := map[string]bool{old: true}
	var seen string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":"ok","values":[{"datetime":"2026-12-11","open":"1","high":"1","low":"1","close":"1","volume":"1"}]}`))
	}))
	defer srv.Close()
	c := NewClient("k", WithCreditLimit(1000), WithCache(
		func(_ context.Context, key string) ([]byte, bool, error) {
			seen = key
			if stale[key] {
				return []byte(`{"status":"ok","values":[{"datetime":"2026-12-10","open":"1","high":"1","low":"1","close":"1","volume":"1"}]}`), true, nil
			}
			return nil, false, nil
		},
		func(context.Context, string, []byte, time.Time) error { return nil },
	))
	c.baseURL = srv.URL
	candles, err := c.DailySeries(context.Background(), "MSFT", 71, "2026-12-11")
	if err != nil {
		t.Fatal(err)
	}
	if seen == old {
		t.Fatalf("cache key %q still matches pre-fix entries", seen)
	}
	if len(candles) != 1 || candles[0].Datetime != "2026-12-11" {
		t.Fatalf("candles = %+v", candles)
	}
}
