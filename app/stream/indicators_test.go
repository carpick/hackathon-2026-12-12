package stream_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/carpick/hackathon-2026-12-12/app/engine"
	"github.com/carpick/hackathon-2026-12-12/app/indicator"
	"github.com/carpick/hackathon-2026-12-12/app/stream"
	"github.com/carpick/hackathon-2026-12-12/internal/testutil"
	"github.com/carpick/hackathon-2026-12-12/internal/timefmt"
)

func TestEVAL5MinSMAFiresOnThirdClosedCandle(t *testing.T) {
	h := testutil.NewHarness(t)
	body := `{"name":"lvl","symbols":["EVAL:L4"],"condition":{"left":{"indicator":{"name":"sma","interval":"5min","time_period":3}},"op":"gt","right":{"value":10.5}}}`
	postRule(t, h, "u", body)
	base := time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC)
	postTicks(t, h, tickLine("EVAL:L4", 10, base))
	postTicks(t, h, tickLine("EVAL:L4", 11, base.Add(5*time.Minute)))
	postTicks(t, h, tickLine("EVAL:L4", 12, base.Add(10*time.Minute)))
	postTicks(t, h, tickLine("EVAL:L4", 12, base.Add(15*time.Minute)))
	if alertCount(t, h, "u") != 1 {
		t.Fatalf("want one alert on 3rd 5min close, got %d", alertCount(t, h, "u"))
	}
	raw := getAlerts(t, h, "u", "1970-01-01T00:00:00.000Z")
	var payload struct {
		Alerts []struct {
			TriggeredAt string `json:"triggered_at"`
		} `json:"alerts"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil || len(payload.Alerts) != 1 {
		t.Fatalf("alerts parse: %v len %d", err, len(payload.Alerts))
	}
	got := payload.Alerts[0].TriggeredAt
	want := timefmt.FormatUTC(base.Add(15 * time.Minute))
	if got != want {
		t.Fatalf("triggered_at %s want %s (3rd close, not delayed)", got, want)
	}
}

func TestIndicatorCrossesAboveOnBarClose(t *testing.T) {
	h := testutil.NewHarness(t)
	body := `{"name":"sma cross","symbols":["EVAL:SMA"],"condition":{"left":{"indicator":{"name":"sma","interval":"1min","time_period":2}},"op":"crosses_above","right":{"value":15}}}`
	postRule(t, h, "u", body)
	base := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	postTicks(t, h, tickLine("EVAL:SMA", 10, base))
	postTicks(t, h, tickLine("EVAL:SMA", 10, base.Add(1*time.Minute)))
	postTicks(t, h, tickLine("EVAL:SMA", 20, base.Add(2*time.Minute)))
	postTicks(t, h, tickLine("EVAL:SMA", 30, base.Add(3*time.Minute)))
	postTicks(t, h, tickLine("EVAL:SMA", 40, base.Add(4*time.Minute)))
	if alertCount(t, h, "u") != 1 {
		t.Fatal("expected one sma cross alert on bar close")
	}
}

func Test1min5minSimultaneousCloseCross(t *testing.T) {
	h := testutil.NewHarness(t)
	body := `{"name":"5m cross","symbols":["EVAL:MX"],"condition":{"left":{"indicator":{"name":"sma","interval":"5min","time_period":2}},"op":"crosses_above","right":{"value":12}}}`
	postRule(t, h, "u", body)
	base := time.Date(2026, 12, 12, 11, 0, 0, 0, time.UTC)
	postTicks(t, h, tickLine("EVAL:MX", 10, base))
	postTicks(t, h, tickLine("EVAL:MX", 10, base.Add(5*time.Minute)))
	postTicks(t, h, tickLine("EVAL:MX", 15, base.Add(10*time.Minute)))
	postTicks(t, h, tickLine("EVAL:MX", 20, base.Add(15*time.Minute)))
	postTicks(t, h, tickLine("EVAL:MX", 30, base.Add(20*time.Minute)))
	if alertCount(t, h, "u") != 1 {
		t.Fatalf("expected one 5min cross, got %d", alertCount(t, h, "u"))
	}
}

func TestIndicatorDeduplication(t *testing.T) {
	h := testutil.NewHarness(t)
	for i := 0; i < 50; i++ {
		body := fmt.Sprintf(`{"name":"dup%d","symbols":["EVAL:DEDUP"],"condition":{"left":{"indicator":{"name":"rsi","interval":"1min","time_period":14}},"op":"lt","right":{"value":5}}}`, i)
		postRule(t, h, "u", body)
	}
	base := time.Date(2026, 12, 12, 13, 0, 0, 0, time.UTC)
	for i := 0; i < 20; i++ {
		ts := base.Add(time.Duration(i) * time.Minute)
		postTicks(t, h, tickLine("EVAL:DEDUP", float64(80+i), ts))
	}
	if alertCount(t, h, "u") != 0 {
		t.Fatalf("expected zero alerts, got %d", alertCount(t, h, "u"))
	}
}

func TestRestartIndicatorContinuity(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "ind.db")
	h1 := testutil.NewHarnessAt(t, dbPath)
	body := `{"name":"rc","symbols":["EVAL:RC"],"condition":{"left":{"price":{}},"op":"gt","right":{"value":0}}}`
	postRule(t, h1, "u", body)
	base := time.Date(2026, 12, 12, 14, 0, 0, 0, time.UTC)
	postTicks(t, h1, tickLine("EVAL:RC", 10, base))
	n1 := alertCount(t, h1, "u")
	if n1 != 1 {
		t.Fatalf("expected one alert before restart, got %d", n1)
	}
	h1.CloseServer()
	h2 := testutil.ReopenHarnessAt(t, dbPath)
	postTicks(t, h2, tickLine("EVAL:RC", 30, base.Add(3*time.Minute)))
	if alertCount(t, h2, "u") != n1 {
		t.Fatal("matched rule must not fire again after restart")
	}
}

func TestRestart5minCrossNoRefire(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "cross.db")
	h1 := testutil.NewHarnessAt(t, dbPath)
	body := `{"name":"x","symbols":["EVAL:C5"],"condition":{"left":{"indicator":{"name":"sma","interval":"5min","time_period":2}},"op":"crosses_above","right":{"value":12}}}`
	postRule(t, h1, "u", body)
	base := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	postTicks(t, h1, tickLine("EVAL:C5", 10, base))
	postTicks(t, h1, tickLine("EVAL:C5", 10, base.Add(5*time.Minute)))
	postTicks(t, h1, tickLine("EVAL:C5", 15, base.Add(10*time.Minute)))
	postTicks(t, h1, tickLine("EVAL:C5", 20, base.Add(15*time.Minute)))
	postTicks(t, h1, tickLine("EVAL:C5", 30, base.Add(20*time.Minute)))
	if alertCount(t, h1, "u") != 1 {
		t.Fatal("expected initial cross alert")
	}
	h1.CloseServer()
	h2 := testutil.ReopenHarnessAt(t, dbPath)
	// Advance 1min buckets; ind_prev/cur must remain latched via persisted snapshot.
	postTicks(t, h2, tickLine("EVAL:C5", 22, base.Add(21*time.Minute)))
	postTicks(t, h2, tickLine("EVAL:C5", 24, base.Add(22*time.Minute)))
	if alertCount(t, h2, "u") != 1 {
		t.Fatal("cross must not refire after restart")
	}
}

func TestEvalBatchRejectsOutOfOrderAfterLiveTicks(t *testing.T) {
	h := testutil.NewHarness(t)
	body := `{"name":"p","symbols":["EVAL:OO"],"condition":{"left":{"indicator":{"name":"sma","interval":"1min","time_period":2}},"op":"gt","right":{"value":0}}}`
	postRule(t, h, "u", body)
	base := time.Date(2026, 12, 12, 16, 0, 0, 0, time.UTC)
	h.Stream.ProcessLiveTick(stream.Tick{Symbol: "EVAL:OO", Price: 10, Timestamp: base})
	h.Stream.ProcessLiveTick(stream.Tick{Symbol: "EVAL:OO", Price: 11, Timestamp: base.Add(time.Minute)})
	req, _ := http.NewRequest(http.MethodPost, h.Server.URL+"/eval/ticks", strings.NewReader(
		`{"ticks":[{"symbol":"EVAL:OO","price":9,"timestamp":"2026-12-12T15:59:00.000Z"}]}`,
	))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("status %d body %s", resp.StatusCode, b)
	}
}

func TestOutOfOrderLiveTickIgnored(t *testing.T) {
	h := testutil.NewHarness(t)
	body := `{"name":"p","symbols":["EVAL:O"],"condition":{"left":{"indicator":{"name":"sma","interval":"1min","time_period":2}},"op":"gt","right":{"value":0}}}`
	postRule(t, h, "u", body)
	base := time.Date(2026, 12, 12, 16, 0, 0, 0, time.UTC)
	h.Stream.ProcessLiveTick(stream.Tick{Symbol: "EVAL:O", Price: 10, Timestamp: base})
	before := h.Stream.IntervalCloseCountForTest("EVAL:O", indicator.Interval1Min)
	h.Stream.ProcessLiveTick(stream.Tick{Symbol: "EVAL:O", Price: 5, Timestamp: base.Add(-time.Minute)})
	after := h.Stream.IntervalCloseCountForTest("EVAL:O", indicator.Interval1Min)
	if before != after {
		t.Fatal("out-of-order tick must not create extra closed bars")
	}
}

func TestWarmupMock(t *testing.T) {
	h := testutil.NewHarness(t)
	h.Stream.SetWarmupFetcher(mockWarmup{closes: []float64{10, 11, 12, 13, 14, 15}})
	body := `{"name":"live","symbols":["AAPL"],"condition":{"left":{"indicator":{"name":"sma","interval":"1min","time_period":3}},"op":"gt","right":{"value":12}}}`
	postRule(t, h, "u", body)
	if err := h.Stream.WarmupSymbol(context.Background(), "AAPL"); err != nil {
		t.Fatal(err)
	}
	n := h.Stream.IntervalCloseCountForTest("AAPL", indicator.Interval1Min)
	if n != 6 {
		t.Fatalf("warmup closes %d want 6", n)
	}
	ts := time.Date(2026, 12, 12, 17, 0, 0, 0, time.UTC)
	postTicks(t, h, tickLine("AAPL", 16, ts))
	if alertCount(t, h, "u") != 1 {
		t.Fatal("expected alert from warmed SMA")
	}
}

func TestWarmupSkipsWhenRingPopulated(t *testing.T) {
	h := testutil.NewHarness(t)
	cw := &countingWarmup{closes: []float64{1, 2, 3}}
	h.Stream.SetWarmupFetcher(cw)
	body := `{"name":"live","symbols":["AAPL"],"condition":{"left":{"indicator":{"name":"sma","interval":"1min","time_period":2}},"op":"gt","right":{"value":0}}}`
	postRule(t, h, "u", body)
	if err := h.Stream.WarmupSymbol(context.Background(), "AAPL"); err != nil {
		t.Fatal(err)
	}
	first := h.Stream.IntervalCloseCountForTest("AAPL", indicator.Interval1Min)
	_ = h.Stream.WarmupSymbol(context.Background(), "AAPL")
	if h.Stream.IntervalCloseCountForTest("AAPL", indicator.Interval1Min) != first {
		t.Fatal("second warmup should not duplicate history")
	}
}

func TestSpecReplacementSameCount(t *testing.T) {
	h := testutil.NewHarness(t)
	body1 := `{"name":"sma","symbols":["EVAL:SP"],"condition":{"left":{"indicator":{"name":"sma","interval":"1min","time_period":2}},"op":"gt","right":{"value":0}}}`
	postRule(t, h, "u", body1)
	base := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	postTicks(t, h, tickLine("EVAL:SP", 10, base))
	postTicks(t, h, tickLine("EVAL:SP", 10, base.Add(time.Minute)))
	postTicks(t, h, tickLine("EVAL:SP", 20, base.Add(2*time.Minute)))
	body2 := `{"name":"ema","symbols":["EVAL:SP"],"condition":{"left":{"indicator":{"name":"ema","interval":"1min","time_period":2}},"op":"crosses_above","right":{"value":14}}}`
	postRule(t, h, "u", body2)
	postTicks(t, h, tickLine("EVAL:SP", 30, base.Add(3*time.Minute)))
	postTicks(t, h, tickLine("EVAL:SP", 40, base.Add(4*time.Minute)))
	if alertCount(t, h, "u") != 1 {
		t.Fatalf("expected ema cross alert after spec swap, got %d", alertCount(t, h, "u"))
	}
}

func TestMACDNegativePeriodRejected(t *testing.T) {
	raw := []byte(`{"name":"x","symbols":["EUR/USD"],"condition":{"left":{"indicator":{"name":"macd","interval":"5min","fast_period":-1,"slow_period":26,"signal_period":9}},"op":"lt","right":{"value":1}}}`)
	_, _, _, err := engine.ValidateCreateRule(raw)
	if err == nil {
		t.Fatal("expected validation error")
	}
}

type mockWarmup struct {
	closes []float64
}

func (m mockWarmup) FetchClosedBars(ctx context.Context, symbol, interval string, outputsize int) ([]indicator.Bar, error) {
	return barsFrom(m.closes, interval, warmupEnd), nil
}

// warmupEnd is when mocked historical bars end (well before the test ticks).
var warmupEnd = time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)

// barsFrom stamps closes as consecutive bars of interval ending at end.
func barsFrom(closes []float64, interval string, end time.Time) []indicator.Bar {
	step := map[string]time.Duration{
		indicator.Interval1Min: time.Minute,
		indicator.Interval5Min: 5 * time.Minute,
		indicator.Interval1H:   time.Hour,
	}[interval]
	out := make([]indicator.Bar, len(closes))
	for i, cl := range closes {
		out[i] = indicator.Bar{Start: end.Add(-time.Duration(len(closes)-i) * step), Close: cl}
	}
	return out
}

type countingWarmup struct {
	closes []float64
	calls  int
}

func (m *countingWarmup) FetchClosedBars(ctx context.Context, symbol, interval string, outputsize int) ([]indicator.Bar, error) {
	m.calls++
	return barsFrom(m.closes, interval, warmupEnd), nil
}

func tickLine(sym string, price float64, ts time.Time) string {
	return `[{"symbol":"` + sym + `","price":` + formatPrice(price) + `,"timestamp":"` + timefmt.FormatUTC(ts) + `"}]`
}

func formatPrice(p float64) string {
	return fmt.Sprintf("%g", p)
}
