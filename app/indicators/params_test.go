package indicators

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/carpick/hackathon-2026-12-12/app/engine"
)

func risingCandles(n int) []Candle {
	out := make([]Candle, n)
	for i := range out {
		out[i] = Candle{Datetime: "d", Close: 100 + float64(i) + math.Sin(float64(i))}
	}
	return out
}

func sameSeries(a, b []float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if math.IsNaN(a[i]) && math.IsNaN(b[i]) {
			continue
		}
		if math.Abs(a[i]-b[i]) > 1e-12 {
			return false
		}
	}
	return true
}

// Daily MACD/BBands must honour the rule's periods and sd, not the defaults.
func TestSeriesForUsesCustomMACDAndBBandsParams(t *testing.T) {
	candles := risingCandles(80)
	closes := Closes(candles)

	sig := "macd_signal"
	macd := engine.IndicatorOperand{Name: "macd", Interval: "1day", FastPeriod: 3, SlowPeriod: 6, SignalPeriod: 2, Output: &sig}
	if got, want := SeriesFor(candles, macd), MACD(closes, 3, 6, 2).Signal; !sameSeries(got, want) {
		t.Fatal("macd ignored custom periods")
	}
	if sameSeries(SeriesFor(candles, macd), MACD(closes, 12, 26, 9).Signal) {
		t.Fatal("custom macd equals default macd")
	}

	up := "upper_band"
	bb := engine.IndicatorOperand{Name: "bbands", Interval: "1day", TimePeriod: 10, SD: 1.5, Output: &up}
	if got, want := SeriesFor(candles, bb), BBands(closes, 10, 1.5).Upper; !sameSeries(got, want) {
		t.Fatal("bbands ignored custom sd")
	}
}

func TestMaxLookbackUsesCustomMACDPeriods(t *testing.T) {
	cond, err := engine.ParseStoredCondition(json.RawMessage(
		`{"left":{"indicator":{"name":"macd","interval":"1day","fast_period":10,"slow_period":40,"signal_period":15}},"op":"gt","right":{"value":0}}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := MaxLookback(cond); got != 55 {
		t.Fatalf("lookback %d want 55 (slow+signal)", got)
	}
}
