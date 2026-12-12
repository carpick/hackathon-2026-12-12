package engine

import (
	"fmt"
	"strconv"
)

const (
	MACDDefaultFast   = 12
	MACDDefaultSlow   = 26
	MACDDefaultSignal = 9
	BBandsDefaultSD   = 2
)

func MACDPeriods(ind IndicatorOperand) (fast, slow, signal int) {
	fast = ind.FastPeriod
	slow = ind.SlowPeriod
	signal = ind.SignalPeriod
	if fast <= 0 {
		fast = MACDDefaultFast
	}
	if slow <= 0 {
		slow = MACDDefaultSlow
	}
	if signal <= 0 {
		signal = MACDDefaultSignal
	}
	return fast, slow, signal
}

func MACDOutput(ind IndicatorOperand) string {
	if ind.Output == nil || *ind.Output == "" {
		return "macd"
	}
	return *ind.Output
}

func MACDOutputs() []string {
	return []string{"macd", "macd_signal", "macd_hist"}
}

func BBandsSD(ind IndicatorOperand) float64 {
	if ind.SD <= 0 {
		return BBandsDefaultSD
	}
	return ind.SD
}

func BBandsOutput(ind IndicatorOperand) string {
	if ind.Output == nil || *ind.Output == "" {
		return "middle_band"
	}
	return *ind.Output
}

func BBandsOutputs() []string {
	return []string{"upper_band", "middle_band", "lower_band"}
}

// IndicatorContextKey is the EvalContext map key for an indicator operand.
func IndicatorContextKey(ind IndicatorOperand) string {
	switch ind.Name {
	case "macd":
		f, s, sig := MACDPeriods(ind)
		key := fmt.Sprintf("indicator:macd:%s:%d:%d:%d", ind.Interval, f, s, sig)
		out := MACDOutput(ind)
		if out != "macd" {
			key += ":" + out
		}
		return key
	case "bbands":
		sd := BBandsSD(ind)
		key := fmt.Sprintf("indicator:bbands:%s:%d:%s", ind.Interval, ind.TimePeriod, formatFloat(sd))
		out := BBandsOutput(ind)
		if out != "middle_band" {
			key += ":" + out
		}
		return key
	default:
		return indicatorKey(ind)
	}
}

func formatFloat(f float64) string {
	return strconv.FormatFloat(f, 'g', -1, 64)
}
