package engine

import "testing"

func TestValidateMACDNegativeFastPeriod(t *testing.T) {
	raw := []byte(`{"name":"x","symbols":["EUR/USD"],"condition":{"left":{"indicator":{"name":"macd","interval":"5min","fast_period":-5,"slow_period":26,"signal_period":9}},"op":"lt","right":{"value":1}}}`)
	_, _, _, err := ValidateCreateRule(raw)
	if err == nil {
		t.Fatal("expected error for negative fast_period")
	}
}

func TestValidateMACDOutput(t *testing.T) {
	raw := []byte(`{"name":"x","symbols":["EUR/USD"],"condition":{"left":{"indicator":{"name":"macd","interval":"5min","fast_period":12,"slow_period":26,"signal_period":9,"output":"nope"}},"op":"lt","right":{"value":1}}}`)
	_, _, _, err := ValidateCreateRule(raw)
	if err == nil {
		t.Fatal("expected error for invalid macd output")
	}
}
