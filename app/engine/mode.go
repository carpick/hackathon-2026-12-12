package engine

import "encoding/json"

const (
	ModeDaily  = "daily"
	ModeStream = "stream"
	ModeNews   = "news"
)

var streamIndicators = map[string]struct{}{
	"sma": {}, "ema": {}, "rsi": {}, "macd": {}, "bbands": {}, "roc": {},
}

var allowedIntervals = map[string]struct{}{
	"1min": {}, "5min": {}, "1h": {}, "1day": {},
}

var intradayIntervals = map[string]struct{}{
	"1min": {}, "5min": {}, "1h": {},
}

// ClassifyMode returns daily, stream, or news based on condition shape.
func ClassifyMode(cond Condition) string {
	hasNews := condHasNews(cond)
	if hasNews && !condHasDailyOperand(cond) && !condHasField(cond) {
		return ModeNews
	}
	if condHasDailyOperand(cond) || condHasField(cond) {
		return ModeDaily
	}
	return ModeStream
}

func condHasNews(c Condition) bool {
	if c.News != nil {
		return true
	}
	for _, child := range c.All {
		if condHasNews(child) {
			return true
		}
	}
	for _, child := range c.Any {
		if condHasNews(child) {
			return true
		}
	}
	return false
}

func condHasDailyOperand(c Condition) bool {
	if c.Comparison {
		return operandHas1Day(c.Left) || operandHas1Day(c.Right)
	}
	for _, child := range c.All {
		if condHasDailyOperand(child) {
			return true
		}
	}
	for _, child := range c.Any {
		if condHasDailyOperand(child) {
			return true
		}
	}
	return false
}

func condHasField(c Condition) bool {
	if c.Comparison {
		return operandHasField(c.Left) || operandHasField(c.Right)
	}
	for _, child := range c.All {
		if condHasField(child) {
			return true
		}
	}
	for _, child := range c.Any {
		if condHasField(child) {
			return true
		}
	}
	return false
}

func operandHas1Day(raw json.RawMessage) bool {
	op, err := ParseOperand(raw)
	if err != nil {
		return false
	}
	if op.Indicator != nil && op.Indicator.Interval == "1day" {
		return true
	}
	return false
}

func operandHasField(raw json.RawMessage) bool {
	op, err := ParseOperand(raw)
	if err != nil {
		return false
	}
	return op.Field != nil
}

// BacktestAllowed reports whether /backtest may run for this rule's condition.
func BacktestAllowed(cond Condition, mode string) (bool, string) {
	if mode == ModeNews {
		return false, "news rules cannot be backtested"
	}
	if hasIntradayIndicator(cond) && mode == ModeStream {
		return false, "stream rules with intraday indicators cannot be backtested on daily candles"
	}
	return true, ""
}

func hasIntradayIndicator(c Condition) bool {
	if c.Comparison {
		return rawHasIntradayIndicator(c.Left) || rawHasIntradayIndicator(c.Right)
	}
	for _, child := range c.All {
		if hasIntradayIndicator(child) {
			return true
		}
	}
	for _, child := range c.Any {
		if hasIntradayIndicator(child) {
			return true
		}
	}
	return false
}

func rawHasIntradayIndicator(raw json.RawMessage) bool {
	op, err := ParseOperand(raw)
	if err != nil || op.Indicator == nil {
		return false
	}
	_, ok := intradayIntervals[op.Indicator.Interval]
	return ok
}
