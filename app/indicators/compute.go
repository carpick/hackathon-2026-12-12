package indicators

import (
	"encoding/json"
	"math"

	"github.com/carpick/hackathon-2026-12-12/app/engine"
)

const (
	defaultMACDFast   = 12
	defaultMACDSlow   = 26
	defaultMACDSignal = 9
	defaultBBandsSD   = 2
)

// MaxLookback scans a condition for the maximum warmup needed for local indicators.
func MaxLookback(cond engine.Condition) int {
	max := 0
	walkLookback(cond, &max)
	return max
}

func walkLookback(c engine.Condition, max *int) {
	if c.News != nil {
		return
	}
	if c.Comparison {
		*max = maxInt(*max, lookbackOperand(c.Left))
		*max = maxInt(*max, lookbackOperand(c.Right))
		return
	}
	for _, ch := range c.All {
		walkLookback(ch, max)
	}
	for _, ch := range c.Any {
		walkLookback(ch, max)
	}
}

func lookbackOperand(raw json.RawMessage) int {
	op, err := engine.ParseOperand(raw)
	if err != nil || op.Indicator == nil {
		return 0
	}
	return periodNeed(op.Indicator.Name, op.Indicator.TimePeriod)
}

func periodNeed(name string, period int) int {
	switch name {
	case "macd":
		// Slow EMA dominates plus signal.
		return defaultMACDSlow + defaultMACDSignal
	case "bbands", "sma", "ema", "rsi", "roc":
		return period
	default:
		return period
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// SeriesFor computes one indicator series aligned with candles (oldest-first).
func SeriesFor(candles []Candle, ind engine.IndicatorOperand) []float64 {
	closes := Closes(candles)
	switch ind.Name {
	case "sma":
		return SMA(closes, ind.TimePeriod)
	case "ema":
		return EMA(closes, ind.TimePeriod)
	case "rsi":
		return RSI(closes, ind.TimePeriod)
	case "roc":
		return ROC(closes, ind.TimePeriod)
	case "macd":
		out := MACD(closes, defaultMACDFast, defaultMACDSlow, defaultMACDSignal)
		return pickMACD(out, ind.Output)
	case "bbands":
		out := BBands(closes, ind.TimePeriod, defaultBBandsSD)
		return pickBBands(out, ind.Output)
	default:
		return nanSlice(len(candles))
	}
}

func pickMACD(out MACDOutput, sel *string) []float64 {
	which := "macd"
	if sel != nil && *sel != "" {
		which = *sel
	}
	switch which {
	case "macd_signal":
		return out.Signal
	case "macd_hist":
		return out.Histogram
	default:
		return out.MACD
	}
}

func pickBBands(out BBandsOutput, sel *string) []float64 {
	which := "middle_band"
	if sel != nil && *sel != "" {
		which = *sel
	}
	switch which {
	case "upper_band":
		return out.Upper
	case "lower_band":
		return out.Lower
	default:
		return out.Middle
	}
}

// ValueAtDate returns the indicator value for the bar with the given date (YYYY-MM-DD).
func ValueAtDate(candles []Candle, ind engine.IndicatorOperand, date string) (float64, bool) {
	series := SeriesFor(candles, ind)
	for i, c := range candles {
		if c.Datetime == date {
			v := series[i]
			if !math.IsNaN(v) && !math.IsInf(v, 0) {
				return v, true
			}
			return 0, false
		}
	}
	return 0, false
}
