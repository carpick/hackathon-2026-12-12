package indicator_test

import (
	"math"
	"testing"
	"time"

	"github.com/carpick/hackathon-2026-12-12/app/engine"
	"github.com/carpick/hackathon-2026-12-12/app/indicator"
	"github.com/carpick/hackathon-2026-12-12/internal/timefmt"
)

func mustParse(s string) time.Time {
	t, err := timefmt.ParseRFC3339(s)
	if err != nil {
		panic(err)
	}
	return t
}

func tol(a, b, pct float64) bool {
	if a == b {
		return true
	}
	denom := math.Max(math.Abs(b), 1e-9)
	return math.Abs(a-b)/denom <= pct
}

func TestSMAEMA(t *testing.T) {
	closes := []float64{22, 22.27, 22.19, 22.08, 22.17, 22.18, 22.13, 22.23, 22.43, 22.24}
	smaSpec := indicator.Spec{IndicatorOperand: engine.IndicatorOperand{Name: "sma", Interval: "1min", TimePeriod: 5}}
	se := indicator.NewSymbolEngine([]indicator.Spec{smaSpec})
	var last map[string]float64
	for _, c := range closes {
		last = se.OnClose("1min", c)
	}
	key := engine.IndicatorContextKey(smaSpec.IndicatorOperand)
	got := last[key]
	want := 22.202
	if !tol(got, want, 0.005) {
		t.Fatalf("sma %v want %v", got, want)
	}

	emaSpec := indicator.Spec{IndicatorOperand: engine.IndicatorOperand{Name: "ema", Interval: "1min", TimePeriod: 5}}
	se2 := indicator.NewSymbolEngine([]indicator.Spec{emaSpec})
	var lastE map[string]float64
	for _, c := range closes {
		lastE = se2.OnClose("1min", c)
	}
	emaKey := engine.IndicatorContextKey(emaSpec.IndicatorOperand)
	emaGot := lastE[emaKey]
	emaWant := 22.1776
	if !tol(emaGot, emaWant, 0.005) {
		t.Fatalf("ema %v want %v", emaGot, emaWant)
	}
}

func TestRSI(t *testing.T) {
	closes := []float64{10, 12, 11, 13, 15, 14, 16}
	spec := indicator.Spec{IndicatorOperand: engine.IndicatorOperand{Name: "rsi", Interval: "1min", TimePeriod: 3}}
	se := indicator.NewSymbolEngine([]indicator.Spec{spec})
	var last map[string]float64
	for _, c := range closes {
		last = se.OnClose("1min", c)
	}
	key := engine.IndicatorContextKey(spec.IndicatorOperand)
	got := last[key]
	want := 80.88235294117646
	if !tol(got, want, 1e-6) {
		t.Fatalf("rsi %v want %v", got, want)
	}
}

func TestMACD(t *testing.T) {
	closes := []float64{
		22.20, 22.27, 22.19, 22.08, 22.17, 22.18, 22.13, 22.23, 22.43, 22.24,
		22.29, 22.15, 22.39, 22.38, 22.61, 23.36, 24.05, 23.75, 23.83, 23.95,
		23.56, 23.72, 23.57, 23.42, 23.52, 23.39, 23.18, 22.99, 22.76, 22.83,
		22.86, 22.94, 23.09, 22.97, 23.11, 23.21, 23.15, 23.10, 23.17, 23.19,
	}
	spec := indicator.Spec{IndicatorOperand: engine.IndicatorOperand{Name: "macd", Interval: "1min", FastPeriod: 12, SlowPeriod: 26, SignalPeriod: 9}}
	se := indicator.NewSymbolEngine([]indicator.Spec{spec})
	var last map[string]float64
	for _, c := range closes {
		last = se.OnClose("1min", c)
	}
	macdKey := engine.IndicatorContextKey(engine.IndicatorOperand{Name: "macd", Interval: "1min", FastPeriod: 12, SlowPeriod: 26, SignalPeriod: 9})
	sigOut := "macd_signal"
	histOut := "macd_hist"
	sigKey := engine.IndicatorContextKey(engine.IndicatorOperand{Name: "macd", Interval: "1min", FastPeriod: 12, SlowPeriod: 26, SignalPeriod: 9, Output: &sigOut})
	histKey := engine.IndicatorContextKey(engine.IndicatorOperand{Name: "macd", Interval: "1min", FastPeriod: 12, SlowPeriod: 26, SignalPeriod: 9, Output: &histOut})
	if _, ok := last[macdKey]; !ok {
		t.Fatal("macd undefined")
	}
	if _, ok := last[sigKey]; !ok {
		t.Fatal("macd signal undefined")
	}
	if !tol(last[histKey], last[macdKey]-last[sigKey], 1e-6) {
		t.Fatalf("hist mismatch macd=%v signal=%v hist=%v", last[macdKey], last[sigKey], last[histKey])
	}
	if last[macdKey] == 0 && last[sigKey] == 0 {
		t.Fatal("macd outputs should be non-zero after warmup series")
	}
}

func TestBBandsROC(t *testing.T) {
	closes := []float64{10, 11, 12, 13, 14, 15, 16, 17, 18, 19}
	bb := indicator.Spec{IndicatorOperand: engine.IndicatorOperand{Name: "bbands", Interval: "5min", TimePeriod: 5, SD: 2}}
	se := indicator.NewSymbolEngine([]indicator.Spec{bb})
	var last map[string]float64
	for _, c := range closes {
		last = se.OnClose("5min", c)
	}
	midKey := engine.IndicatorContextKey(engine.IndicatorOperand{Name: "bbands", Interval: "5min", TimePeriod: 5, SD: 2})
	if !tol(last[midKey], 17, 0.005) {
		t.Fatalf("middle %v", last[midKey])
	}
	upper := "upper_band"
	upperKey := engine.IndicatorContextKey(engine.IndicatorOperand{Name: "bbands", Interval: "5min", TimePeriod: 5, SD: 2, Output: &upper})
	if last[upperKey] <= last[midKey] {
		t.Fatalf("upper should exceed middle")
	}

	roc := indicator.Spec{IndicatorOperand: engine.IndicatorOperand{Name: "roc", Interval: "1min", TimePeriod: 3}}
	se2 := indicator.NewSymbolEngine([]indicator.Spec{roc})
	for _, c := range closes {
		last = se2.OnClose("1min", c)
	}
	rocKey := engine.IndicatorContextKey(roc.IndicatorOperand)
	want := ((19.0 - 16.0) / 16.0) * 100
	if !tol(last[rocKey], want, 0.005) {
		t.Fatalf("roc %v want %v", last[rocKey], want)
	}
}

func TestCandleCloseOnBucket(t *testing.T) {
	c := &indicator.IntervalCandles{Interval: indicator.Interval1Min}
	ts0 := mustParse("2026-12-12T10:00:00.000Z")
	ts1 := mustParse("2026-12-12T10:00:30.000Z")
	ts2 := mustParse("2026-12-12T10:01:00.000Z")
	c.OnTick(1, ts0)
	_, closed, _ := c.OnTick(2, ts1)
	if closed {
		t.Fatal("same bucket should not close")
	}
	cl, closed, ok := c.OnTick(3, ts2)
	if !closed || cl != 2 || !ok {
		t.Fatalf("close %v closed %v ok %v", cl, closed, ok)
	}
	if c.Open == nil || c.Open.Close != 3 {
		t.Fatal("open candle")
	}
	if c.Closes.Len() != 1 {
		t.Fatal("ring len")
	}
}

func TestCandleIgnoresOutOfOrderTick(t *testing.T) {
	c := &indicator.IntervalCandles{Interval: indicator.Interval1Min}
	ts0 := mustParse("2026-12-12T10:01:00.000Z")
	c.OnTick(5, ts0)
	_, _, ok := c.OnTick(1, mustParse("2026-12-12T10:00:00.000Z"))
	if ok {
		t.Fatal("older bucket tick should be ignored")
	}
}
