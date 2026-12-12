package indicator_test

import (
	"testing"

	"github.com/carpick/hackathon-2026-12-12/app/engine"
	"github.com/carpick/hackathon-2026-12-12/app/indicator"
)

func TestReplayMatchesIncremental(t *testing.T) {
	closes := []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20}
	specs := []indicator.Spec{
		{IndicatorOperand: engine.IndicatorOperand{Name: "sma", Interval: "1min", TimePeriod: 5}},
		{IndicatorOperand: engine.IndicatorOperand{Name: "ema", Interval: "1min", TimePeriod: 5}},
		{IndicatorOperand: engine.IndicatorOperand{Name: "rsi", Interval: "1min", TimePeriod: 14}},
		{IndicatorOperand: engine.IndicatorOperand{Name: "roc", Interval: "1min", TimePeriod: 3}},
		{IndicatorOperand: engine.IndicatorOperand{Name: "bbands", Interval: "1min", TimePeriod: 5, SD: 2}},
		{IndicatorOperand: engine.IndicatorOperand{Name: "macd", Interval: "1min", FastPeriod: 3, SlowPeriod: 6, SignalPeriod: 3}},
	}
	se := indicator.NewSymbolEngine(specs)
	for _, c := range closes {
		se.OnClose("1min", c)
	}
	inc := se.CurValues()

	se2 := indicator.NewSymbolEngine(specs)
	se2.Replay("1min", closes)
	replayed := se2.CurValues()
	for k, v := range inc {
		if cv, ok := replayed[k]; !ok || !tol(v, cv, 1e-9) {
			t.Fatalf("key %s incremental %v replay %v", k, v, cv)
		}
	}
}
