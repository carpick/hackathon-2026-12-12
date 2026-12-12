package engine

import (
	"encoding/json"
	"math"
)

type OperandResolver func(op Operand, prev, cur EvalContext) (float64, bool)

type OperatorFunc func(leftPrev, leftCur, rightPrev, rightCur float64) bool

var operandResolvers = map[string]OperandResolver{
	"value":     resolveValue,
	"price":     resolvePrice,
	"indicator": resolveIndicator,
	"field":     resolveField,
}

var operators = map[string]OperatorFunc{
	"gt":            opGT,
	"gte":           opGTE,
	"lt":            opLT,
	"lte":           opLTE,
	"crosses_above": opCrossesAbove,
	"crosses_below": opCrossesBelow,
}

func resolveValue(op Operand, _, cur EvalContext) (float64, bool) {
	if op.Value == nil {
		return 0, false
	}
	return *op.Value, true
}

func resolvePrice(_ Operand, prev, cur EvalContext) (float64, bool) {
	ctx := cur
	if ctx == nil {
		ctx = prev
	}
	v, ok := ctx["price"]
	return v, ok
}

func resolveIndicator(op Operand, prev, cur EvalContext) (float64, bool) {
	if op.Indicator == nil {
		return 0, false
	}
	key := indicatorKey(*op.Indicator)
	ctx := cur
	if ctx == nil {
		ctx = prev
	}
	v, ok := ctx[key]
	return v, ok
}

func resolveField(op Operand, prev, cur EvalContext) (float64, bool) {
	if op.Field == nil {
		return 0, false
	}
	ctx := cur
	if ctx == nil {
		ctx = prev
	}
	v, ok := ctx["field:"+*op.Field]
	return v, ok
}

func indicatorKey(ind IndicatorOperand) string {
	key := "indicator:" + ind.Name + ":" + ind.Interval + ":" + itoa(ind.TimePeriod)
	if ind.Output != nil {
		key += ":" + *ind.Output
	}
	return key
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func opGT(_, a, _, b float64) bool  { return a > b }
func opGTE(_, a, _, b float64) bool { return a >= b }
func opLT(_, a, _, b float64) bool  { return a < b }
func opLTE(_, a, _, b float64) bool { return a <= b }

func opCrossesAbove(leftPrev, leftCur, rightPrev, rightCur float64) bool {
	return leftPrev <= rightPrev && leftCur > rightCur
}

func opCrossesBelow(leftPrev, leftCur, rightPrev, rightCur float64) bool {
	return leftPrev >= rightPrev && leftCur < rightCur
}

func evalCompare(leftRaw, rightRaw json.RawMessage, op string, prev, cur EvalContext) bool {
	fn, ok := operators[op]
	if !ok {
		return false
	}
	leftPrev, leftCur, lok := resolveOperandPair(leftRaw, prev, cur)
	rightPrev, rightCur, rok := resolveOperandPair(rightRaw, prev, cur)
	if !lok || !rok {
		return false
	}
	if prev == nil && (op == "crosses_above" || op == "crosses_below") {
		return false
	}
	if prev == nil {
		leftPrev, rightPrev = leftCur, rightCur
	}
	return fn(leftPrev, leftCur, rightPrev, rightCur)
}

func resolveOperandPair(raw json.RawMessage, prev, cur EvalContext) (float64, float64, bool) {
	op, err := ParseOperand(raw)
	if err != nil {
		return 0, 0, false
	}
	_, resolver, ok := operandKind(raw)
	if !ok {
		return 0, 0, false
	}
	curV, cok := resolver(op, prev, cur)
	if !cok {
		return 0, 0, false
	}
	if prev == nil {
		return curV, curV, true
	}
	prevV, pok := resolver(op, prev, nil)
	if !pok {
		return 0, 0, false
	}
	return prevV, curV, true
}

// Eval evaluates a condition against evaluation contexts.
func Eval(cond Condition, prev, cur EvalContext) bool {
	if cond.News != nil {
		// News firing is handled outside pure eval; undefined operand → false.
		v, ok := cur["news"]
		return ok && v > 0
	}
	if len(cond.All) > 0 {
		for _, c := range cond.All {
			if !Eval(c, prev, cur) {
				return false
			}
		}
		return true
	}
	if len(cond.Any) > 0 {
		for _, c := range cond.Any {
			if Eval(c, prev, cur) {
				return true
			}
		}
		return false
	}
	if cond.Comparison {
		return evalCompare(cond.Left, cond.Right, cond.Op, prev, cur)
	}
	return false
}

func isFinite(f float64) bool {
	return !math.IsNaN(f) && !math.IsInf(f, 0)
}
