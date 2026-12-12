package engine

import (
	"encoding/json"
	"math"
	"testing"
)

func TestRejectNonFiniteValue(t *testing.T) {
	raw, _ := json.Marshal(map[string]float64{"value": math.Inf(1)})
	err := validateOperand("condition.right", raw)
	if err == nil || err.Error() == "" {
		t.Fatalf("expected finite error got %v", err)
	}
}
