package engine

import "encoding/json"

// Condition is a parsed rule condition AST node.
type Condition struct {
	All        []Condition     `json:"all,omitempty"`
	Any        []Condition     `json:"any,omitempty"`
	Left       json.RawMessage `json:"left,omitempty"`
	Op         string          `json:"op,omitempty"`
	Right      json.RawMessage `json:"right,omitempty"`
	News       *NewsCondition  `json:"-"`
	Comparison bool            `json:"-"`
}

type NewsCondition struct {
	Contains string `json:"contains,omitempty"`
}

type Operand struct {
	Value     *float64          `json:"value,omitempty"`
	Price     *struct{}         `json:"price,omitempty"`
	Indicator *IndicatorOperand `json:"indicator,omitempty"`
	Field     *string           `json:"field,omitempty"`
}

type IndicatorOperand struct {
	Name         string  `json:"name"`
	Interval     string  `json:"interval"`
	TimePeriod   int     `json:"time_period,omitempty"`
	FastPeriod   int     `json:"fast_period,omitempty"`
	SlowPeriod   int     `json:"slow_period,omitempty"`
	SignalPeriod int     `json:"signal_period,omitempty"`
	SD           float64 `json:"sd,omitempty"`
	Output       *string `json:"output,omitempty"`
}

type EvalContext map[string]float64
