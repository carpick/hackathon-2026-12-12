package engine

import (
	"encoding/json"
	"strings"
	"testing"
)

func createBody(cond string) []byte {
	return []byte(`{"name":"x","symbols":["EVAL:A"],"condition":` + cond + `}`)
}

func TestCreateRejectsRulesThatCanNeverFire(t *testing.T) {
	cases := map[string]string{
		"output on sma":  `{"left":{"indicator":{"name":"sma","interval":"1min","time_period":5,"output":"upper_band"}},"op":"gt","right":{"value":0}}`,
		"period too big": `{"left":{"indicator":{"name":"ema","interval":"5min","time_period":501}},"op":"gt","right":{"value":0}}`,
		"macd too slow":  `{"left":{"indicator":{"name":"macd","interval":"1h","fast_period":12,"slow_period":900}},"op":"gt","right":{"value":0}}`,
		"nested":         `{"all":[{"left":{"price":{}},"op":"gt","right":{"value":1}},{"left":{"indicator":{"name":"bbands","interval":"1day","time_period":600}},"op":"gt","right":{"value":0}}]}`,
	}
	for name, cond := range cases {
		t.Run(name, func(t *testing.T) {
			if _, _, _, err := ValidateCreateRule(createBody(cond)); err == nil {
				t.Fatal("expected validation error")
			} else if !strings.Contains(err.Error(), "condition") {
				t.Fatalf("error should cite the path: %v", err)
			}
		})
	}
}

// Rules stored before the limits existed must still load at startup.
func TestStoredConditionStaysLenient(t *testing.T) {
	raw := json.RawMessage(`{"left":{"indicator":{"name":"sma","interval":"1min","time_period":800,"output":"x"}},"op":"gt","right":{"value":0}}`)
	if _, err := ParseStoredCondition(raw); err != nil {
		t.Fatalf("stored rule must parse: %v", err)
	}
}

// Hand-built conditions (no compiled operands) and parsed ones evaluate identically.
func TestEvalCompiledMatchesRawFallback(t *testing.T) {
	raw := json.RawMessage(`{"left":{"indicator":{"name":"macd","interval":"5min","output":"macd_hist"}},"op":"crosses_above","right":{"value":0}}`)
	parsed, err := ParseStoredCondition(raw)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.leftC == nil || parsed.rightC == nil {
		t.Fatal("operands not compiled")
	}
	hand := Condition{Comparison: true, Left: parsed.Left, Op: parsed.Op, Right: parsed.Right}
	key := "indicator:macd:5min:12:26:9:macd_hist"
	prev := EvalContext{"price": 1, key: -0.5}
	cur := EvalContext{"price": 1, key: 0.5}
	if !Eval(parsed, prev, cur) || !Eval(hand, prev, cur) {
		t.Fatal("cross not detected")
	}
	if Eval(parsed, cur, cur) != Eval(hand, cur, cur) {
		t.Fatal("compiled and raw evaluation differ")
	}
}
