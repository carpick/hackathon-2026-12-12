package twelvedata

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// News and fundamentals callers build params without apikey; doRequest must add it.
func TestNewsRequestCarriesAPIKey(t *testing.T) {
	var gotKey atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey.Store(r.URL.Query().Get("apikey"))
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer srv.Close()
	c := NewClient("secret-key", WithBaseURL(srv.URL))
	if _, err := c.FetchNews(context.Background(), "AAPL"); err != nil {
		t.Fatal(err)
	}
	if k, _ := gotKey.Load().(string); k != "secret-key" {
		t.Fatalf("news request apikey=%q", k)
	}
}

// Transport errors (*url.Error) embed the full URL; the key must not reach logs.
func TestTransportErrorRedactsAPIKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	base := srv.URL
	srv.Close() // connection refused
	c := NewClient("secret-key", WithBaseURL(base))
	_, err := c.DailySeries(context.Background(), "AAPL", 5, "2026-12-11")
	if err == nil {
		t.Fatal("expected transport error")
	}
	if strings.Contains(err.Error(), "secret-key") {
		t.Fatalf("api key leaked: %v", err)
	}
	var ue *url.Error
	if !errors.As(err, &ue) {
		t.Fatal("redacted error must still unwrap to *url.Error")
	}
}

func TestRedactSecretNoop(t *testing.T) {
	e := errors.New("plain")
	if RedactSecret(e, "k") != e || RedactSecret(nil, "k") != nil || RedactSecret(e, "") != e {
		t.Fatal("RedactSecret must return err unchanged when nothing to hide")
	}
}

func TestMemCacheExpiresAndSweeps(t *testing.T) {
	m := newMemCache()
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	m.Store("a", []byte("1"), now.Add(time.Minute))
	if _, ok := m.Load("a", now); !ok {
		t.Fatal("fresh entry missing")
	}
	if _, ok := m.Load("a", now.Add(2*time.Minute)); ok {
		t.Fatal("expired entry served")
	}
	// Expired entries are swept on insert even if never read again.
	past := time.Now().Add(-time.Hour)
	for i := 0; i < sweepEvery; i++ {
		m.Store(fmt.Sprintf("old-%d", i), []byte("x"), past)
	}
	if m.Len() > 1 {
		t.Fatalf("expired entries not swept: %d left", m.Len())
	}
}

func TestParseIntradayBarsDropsFormingBar(t *testing.T) {
	raw := []byte(`{"status":"ok","values":[
		{"datetime":"2026-12-12 10:03:00","close":"4"},
		{"datetime":"2026-12-12 10:02:00","close":"3"},
		{"datetime":"2026-12-12 10:01:00","close":"2"}]}`)
	bars, err := parseIntradayBars(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(bars) != 2 || bars[0].Close != 2 || bars[1].Close != 3 {
		t.Fatalf("bars %+v", bars)
	}
	if !bars[1].Start.Equal(time.Date(2026, 12, 12, 10, 2, 0, 0, time.UTC)) {
		t.Fatalf("start %v", bars[1].Start)
	}
}
