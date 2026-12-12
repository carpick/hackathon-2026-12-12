package engine

import "encoding/json"

func ParseStoredCondition(raw json.RawMessage) (Condition, error) {
	return validateCondition("condition", raw)
}
