package engine

import (
	"strings"
	"testing"
)

func TestValidateIntervalMixRejectsFieldWithIntraday(t *testing.T) {
	raw := []byte(`{"name":"x","symbols":["AAPL"],"condition":{"all":[{"left":{"field":"statistics.valuations_metrics.trailing_pe"},"op":"gt","right":{"value":10}},{"left":{"indicator":{"name":"rsi","interval":"5min","time_period":14}},"op":"lt","right":{"value":30}}]}}`)
	_, _, _, err := ValidateCreateRule(raw)
	if err == nil {
		t.Fatal("expected validation error")
	}
	if !strings.Contains(err.Error(), "cannot mix daily operands") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidateIntervalMixAllowsFieldWith1day(t *testing.T) {
	raw := []byte(`{"name":"x","symbols":["AAPL"],"condition":{"all":[{"left":{"field":"statistics.valuations_metrics.trailing_pe"},"op":"gt","right":{"value":10}},{"left":{"indicator":{"name":"sma","interval":"1day","time_period":20}},"op":"gt","right":{"value":100}}]}}`)
	_, _, mode, err := ValidateCreateRule(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if mode != ModeDaily {
		t.Fatalf("mode %q want daily", mode)
	}
}
