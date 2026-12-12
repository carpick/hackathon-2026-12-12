package engine

import (
	"encoding/json"
	"strconv"
)

// CollectIntradayIndicators returns unique intraday indicator operands in a condition tree.
func CollectIntradayIndicators(cond Condition) []IndicatorOperand {
	var out []IndicatorOperand
	seen := map[string]struct{}{}
	walkCollect(cond, &out, seen)
	return out
}

func walkCollect(c Condition, out *[]IndicatorOperand, seen map[string]struct{}) {
	if c.News != nil {
		return
	}
	if c.Comparison {
		collectOperand(c.Left, out, seen)
		collectOperand(c.Right, out, seen)
		return
	}
	for _, ch := range c.All {
		walkCollect(ch, out, seen)
	}
	for _, ch := range c.Any {
		walkCollect(ch, out, seen)
	}
}

func collectOperand(raw json.RawMessage, out *[]IndicatorOperand, seen map[string]struct{}) {
	op, err := ParseOperand(raw)
	if err != nil || op.Indicator == nil {
		return
	}
	if _, ok := intradayIntervals[op.Indicator.Interval]; !ok {
		return
	}
	ind := *op.Indicator
	switch ind.Name {
	case "macd":
		ind.Output = nil
	case "bbands":
		ind.Output = nil
	}
	key := instanceKey(ind)
	if _, ok := seen[key]; ok {
		return
	}
	seen[key] = struct{}{}
	*out = append(*out, ind)
}

func instanceKey(ind IndicatorOperand) string {
	switch ind.Name {
	case "macd":
		f, s, sig := MACDPeriods(ind)
		return "macd:" + ind.Interval + fmtInt(f) + ":" + fmtInt(s) + ":" + fmtInt(sig)
	case "bbands":
		return "bbands:" + ind.Interval + ":" + fmtInt(ind.TimePeriod) + ":" + formatFloat(BBandsSD(ind))
	default:
		return ind.Name + ":" + ind.Interval + ":" + fmtInt(ind.TimePeriod)
	}
}

func fmtInt(n int) string {
	return strconv.Itoa(n)
}
