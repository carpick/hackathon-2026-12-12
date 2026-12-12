package twelvedata

import (
	"time"

	"github.com/carpick/hackathon-2026-12-12/app/indicators"
)

// Calendar helpers for backtest windows.

func IsCryptoForex(symbol string) bool {
	for _, ch := range symbol {
		if ch == '/' {
			return true
		}
	}
	return false
}

// LastClosedDailyDate is the date of the last fully closed daily bar (excludes today UTC).
func LastClosedDailyDate(now time.Time, symbol string) string {
	utc := now.UTC()
	if IsCryptoForex(symbol) {
		return utc.AddDate(0, 0, -1).Format("2006-01-02")
	}
	// US equities: exclude today's session until complete; use previous trading day heuristic:
	// If weekend, roll back to Friday.
	d := time.Date(utc.Year(), utc.Month(), utc.Day(), 0, 0, 0, 0, time.UTC)
	for {
		wd := d.Weekday()
		if wd != time.Saturday && wd != time.Sunday {
			break
		}
		d = d.AddDate(0, 0, -1)
	}
	// Before market close (16:00 ET ≈ 21:00 UTC winter) treat today as open — use simple UTC day cutoff
	// matching hackathon spec: exclude calendar "today" for stocks by stepping back one trading day.
	today := time.Date(utc.Year(), utc.Month(), utc.Day(), 0, 0, 0, 0, time.UTC)
	if d.Equal(today) {
		d = prevTradingDay(d)
	}
	return d.Format("2006-01-02")
}

func prevTradingDay(d time.Time) time.Time {
	d = d.AddDate(0, 0, -1)
	for d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
		d = d.AddDate(0, 0, -1)
	}
	return d
}

// SelectWindow returns up to days bars ending at lastClosed (inclusive), oldest-first,
// plus full candle history slice used for indicators.
func SelectWindow(candles []indicators.Candle, symbol, lastClosed string, days int) []indicators.Candle {
	if len(candles) == 0 || days <= 0 {
		return nil
	}
	// Drop any bars after lastClosed (today's open bar).
	end := -1
	for i, c := range candles {
		if c.Datetime <= lastClosed {
			end = i
		}
	}
	if end < 0 {
		return nil
	}
	closed := candles[:end+1]

	if IsCryptoForex(symbol) {
		start := len(closed) - days
		if start < 0 {
			start = 0
		}
		return closed[start:]
	}
	// Stocks: last N trading days (actual bars present).
	if len(closed) <= days {
		return closed
	}
	return closed[len(closed)-days:]
}

// DayBefore returns the datetime string of the bar before date in candles, or "".
func DayBefore(candles []indicators.Candle, date string) string {
	idx := -1
	for i, c := range candles {
		if c.Datetime == date {
			idx = i
			break
		}
	}
	if idx <= 0 {
		return ""
	}
	return candles[idx-1].Datetime
}
