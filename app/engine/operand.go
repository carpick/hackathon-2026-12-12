package engine

import (
	"encoding/json"
	"fmt"
)

func ParseOperand(raw json.RawMessage) (Operand, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return Operand{}, err
	}
	if len(m) != 1 {
		return Operand{}, fmt.Errorf("operand must have exactly one key")
	}
	var op Operand
	if err := json.Unmarshal(raw, &op); err != nil {
		return Operand{}, err
	}
	return op, nil
}

func operandKind(raw json.RawMessage) (string, OperandResolver, bool) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil || len(m) != 1 {
		return "", nil, false
	}
	for k := range m {
		r, ok := operandResolvers[k]
		return k, r, ok
	}
	return "", nil, false
}
