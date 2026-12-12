package engine

import (
	"encoding/json"
	"testing"
)

func TestEvalIndicatorPresentInCurOnlyForLevelCompare(t *testing.T) {
	raw := []byte(`{"left":{"indicator":{"name":"sma","interval":"5min","time_period":3}},"op":"gt","right":{"value":10.5}}`)
	cond, err := validateCondition("condition", raw)
	if err != nil {
		t.Fatal(err)
	}
	prev := EvalContext{}
	cur := EvalContext{cond.leftC.key: 11}
	if !Eval(cond, prev, cur) {
		t.Fatal("gt should be true when indicator is defined in cur but not prev")
	}
}

func TestEvalIndicatorPresentInCurOnlyNotCross(t *testing.T) {
	raw := []byte(`{"left":{"indicator":{"name":"sma","interval":"5min","time_period":3}},"op":"crosses_above","right":{"value":10.5}}`)
	cond, err := validateCondition("condition", raw)
	if err != nil {
		t.Fatal(err)
	}
	prev := EvalContext{}
	cur := EvalContext{cond.leftC.key: 11}
	if Eval(cond, prev, cur) {
		t.Fatal("cross must not fire without prior indicator value in prev")
	}
}

func TestEvalMissingCurOperandNotFromPrev(t *testing.T) {
	raw := []byte(`{"left":{"price":{}},"op":"gt","right":{"value":0}}`)
	cond, err := validateCondition("condition", raw)
	if err != nil {
		t.Fatal(err)
	}
	prev := EvalContext{"price": 5}
	cur := EvalContext{}
	if Eval(cond, prev, cur) {
		t.Fatal("operand missing in cur must be false, not read from prev")
	}
}
func TestEvalCrossesWithPrev(t *testing.T) {
	raw := []byte(`{"left":{"price":{}},"op":"crosses_above","right":{"value":0}}`)
	cond, err := validateCondition("condition", raw)
	if err != nil {
		t.Fatal(err)
	}
	prev := EvalContext{"price": -1}
	cur := EvalContext{"price": 1}
	if !Eval(cond, prev, cur) {
		t.Fatal("expected crossing")
	}
}

func TestEvalCrossesNoPrev(t *testing.T) {
	raw := []byte(`{"left":{"price":{}},"op":"crosses_above","right":{"value":1}}`)
	cond, err := validateCondition("condition", raw)
	if err != nil {
		t.Fatal(err)
	}
	cur := EvalContext{"price": 2}
	if Eval(cond, nil, cur) {
		t.Fatal("expected false when prev is nil")
	}
}

func TestEvalUndefinedOperand(t *testing.T) {
	raw := []byte(`{"left":{"price":{}},"op":"gt","right":{"value":1}}`)
	cond, err := validateCondition("condition", raw)
	if err != nil {
		t.Fatal(err)
	}
	if Eval(cond, EvalContext{}, EvalContext{}) {
		t.Fatal("undefined price should be false")
	}
}

func TestEvalAllAny(t *testing.T) {
	raw := []byte(`{"any":[{"left":{"value":1},"op":"gt","right":{"value":0}},{"left":{"value":0},"op":"gt","right":{"value":5}}]}`)
	cond, err := validateCondition("condition", raw)
	if err != nil {
		t.Fatal(err)
	}
	if !Eval(cond, nil, EvalContext{}) {
		t.Fatal("any branch should succeed via value operand")
	}
}

func TestOperandSingleKeyValidation(t *testing.T) {
	_, err := validateCondition("condition", json.RawMessage(`{"left":{"price":{},"value":1},"op":"gt","right":{"value":1}}`))
	if err == nil {
		t.Fatal("expected error")
	}
}
