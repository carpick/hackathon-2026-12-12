package indicators

import (
	"math"
	"testing"
)

func TestSMAEMA(t *testing.T) {
	closes := []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	sma := SMA(closes, 3)
	if !math.IsNaN(sma[0]) || !approx(sma[2], 2) || !approx(sma[9], 9) {
		t.Fatalf("sma %+v", sma)
	}
	ema := EMA(closes, 3)
	if !math.IsNaN(ema[0]) || !approx(ema[2], 2) {
		t.Fatalf("ema %+v", ema)
	}
}

func TestRSI(t *testing.T) {
	closes := []float64{44, 44.34, 44.09, 43.61, 44.33, 44.83, 45.10, 45.42, 45.84, 46.08, 45.89, 46.03, 45.61, 46.28, 46.28, 46.00}
	r := RSI(closes, 14)
	want := 70.53
	if !approx(r[15], want, 2.0) {
		t.Fatalf("rsi[15]=%v want ~%v", r[15], want)
	}
}

func TestROC(t *testing.T) {
	closes := []float64{10, 11, 12, 13}
	r := ROC(closes, 1)
	if !approx(r[3], 8.333333333333334) {
		t.Fatalf("roc %+v", r)
	}
}

func TestMACDOutputs(t *testing.T) {
	closes := make([]float64, 60)
	for i := range closes {
		closes[i] = float64(i) + 50
	}
	out := MACD(closes, 12, 26, 9)
	if math.IsNaN(out.MACD[59]) || math.IsNaN(out.Signal[59]) {
		t.Fatalf("macd not warmed up")
	}
}

func TestBBandsPopulationSD(t *testing.T) {
	closes := []float64{1, 2, 3, 4, 5}
	b := BBands(closes, 5, 2)
	m := mean(closes)
	sd := populationStdDev(closes)
	if !approx(b.Middle[4], m) || !approx(b.Upper[4], m+2*sd) {
		t.Fatalf("bbands %+v", b)
	}
}

func approx(got, want float64, tol ...float64) bool {
	t := 1e-9
	if len(tol) > 0 {
		t = tol[0]
	}
	return math.Abs(got-want) <= t
}
