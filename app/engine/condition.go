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

	// Pre-resolved operands, filled by validation so Eval does not re-parse JSON on
	// every tick. Conditions built by hand leave them nil and fall back to parsing.
	leftC, rightC *compiledOperand
}

// compiledOperand is an operand resolved once at rule parse time.
type compiledOperand struct {
	kind  string // value | price | indicator | field
	value float64
	key   string // EvalContext key for price/indicator/field
}

func compileOperand(raw json.RawMessage) (*compiledOperand, bool) {
	kind, _, ok := operandKind(raw)
	if !ok {
		return nil, false
	}
	op, err := ParseOperand(raw)
	if err != nil {
		return nil, false
	}
	c := &compiledOperand{kind: kind}
	switch kind {
	case "value":
		if op.Value == nil {
			return nil, false
		}
		c.value = *op.Value
	case "price":
		c.key = "price"
	case "indicator":
		if op.Indicator == nil {
			return nil, false
		}
		c.key = IndicatorContextKey(*op.Indicator)
	case "field":
		if op.Field == nil {
			return nil, false
		}
		c.key = "field:" + *op.Field
	default:
		return nil, false
	}
	return c, true
}

func (c *compiledOperand) resolve(ctx EvalContext) (float64, bool) {
	if c.kind == "value" {
		return c.value, true
	}
	if ctx == nil {
		return 0, false
	}
	v, ok := ctx[c.key]
	return v, ok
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
