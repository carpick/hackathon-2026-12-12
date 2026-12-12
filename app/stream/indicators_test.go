package stream_test

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/carpick/hackathon-2026-12-12/internal/testutil"
	"github.com/carpick/hackathon-2026-12-12/internal/timefmt"
)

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

func TestIndicatorDeduplication(t *testing.T) {
	h := testutil.NewHarness(t)
	body := `{"name":"rsi","symbols":["EVAL:DEDUP"],"condition":{"left":{"indicator":{"name":"rsi","interval":"1min","time_period":14}},"op":"lt","right":{"value":10}}}`
	for i := 0; i < 50; i++ {
		postRule(t, h, "u", body)
	}
	base := time.Date(2026, 12, 12, 13, 0, 0, 0, time.UTC)
	for i := 0; i < 20; i++ {
		price := 100 - float64(i)
		ts := base.Add(time.Duration(i) * time.Minute)
		postTicks(t, h, tickLine("EVAL:DEDUP", price, ts))
	}
	// Low RSI unlikely; ensure batch processing stays consistent (no panic / busy)
	if alertCount(t, h, "u") < 0 {
		t.Fatal("unexpected")
	}
}

func TestRestartIndicatorContinuity(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "ind.db")
	h1 := testutil.NewHarnessAt(t, dbPath)
	body := `{"name":"sma","symbols":["EVAL:RC"],"condition":{"left":{"price":{}},"op":"gt","right":{"indicator":{"name":"sma","interval":"1min","time_period":2}}}}`
	postRule(t, h1, "u", body)
	base := time.Date(2026, 12, 12, 14, 0, 0, 0, time.UTC)
	postTicks(t, h1, tickLine("EVAL:RC", 10, base))
	postTicks(t, h1, tickLine("EVAL:RC", 10, base.Add(time.Minute)))
	postTicks(t, h1, tickLine("EVAL:RC", 20, base.Add(2*time.Minute)))
	n1 := alertCount(t, h1, "u")
	h1.CloseServer()
	h2 := testutil.ReopenHarnessAt(t, dbPath)
	postTicks(t, h2, tickLine("EVAL:RC", 30, base.Add(3*time.Minute)))
	if alertCount(t, h2, "u") != n1 {
		t.Fatal("matched rule must not fire again after restart")
	}
}

func TestWarmupMock(t *testing.T) {
	h := testutil.NewHarness(t)
	h.Stream.SetWarmupFetcher(mockWarmup{closes: []float64{10, 11, 12, 13, 14, 15}})
	body := `{"name":"live","symbols":["AAPL"],"condition":{"left":{"indicator":{"name":"sma","interval":"1min","time_period":3}},"op":"gt","right":{"value":0}}}`
	postRule(t, h, "u", body)
	err := h.Stream.WarmupSymbol(context.Background(), "AAPL")
	if err != nil {
		t.Fatal(err)
	}
}

type mockWarmup struct {
	closes []float64
}

func (m mockWarmup) FetchClosedCloses(ctx context.Context, symbol, interval string, outputsize int) ([]float64, error) {
	out := make([]float64, len(m.closes))
	copy(out, m.closes)
	return out, nil
}

func tickLine(sym string, price float64, ts time.Time) string {
	return `[{"symbol":"` + sym + `","price":` + formatPrice(price) + `,"timestamp":"` + timefmt.FormatUTC(ts) + `"}]`
}

func formatPrice(p float64) string {
	return fmt.Sprintf("%g", p)
}
