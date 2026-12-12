package indicator

import (
	"fmt"

	"github.com/carpick/hackathon-2026-12-12/app/engine"
)

// Spec is a deduplicated indicator instance key.
type Spec struct {
	engine.IndicatorOperand
}

func (s Spec) Key() string {
	return engine.IndicatorContextKey(s.IndicatorOperand)
}

// SpecKey is a hashable key without output (one instance serves all outputs).
func (s Spec) InstanceKey() string {
	switch s.Name {
	case "macd":
		f, sl, sig := engine.MACDPeriods(s.IndicatorOperand)
		return fmt.Sprintf("macd:%s:%d:%d:%d", s.Interval, f, sl, sig)
	case "bbands":
		sd := engine.BBandsSD(s.IndicatorOperand)
		return fmt.Sprintf("bbands:%s:%d:%g", s.Interval, s.TimePeriod, sd)
	default:
		return fmt.Sprintf("%s:%s:%d", s.Name, s.Interval, s.TimePeriod)
	}
}
