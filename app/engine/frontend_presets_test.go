package engine

import (
	"encoding/json"
	"testing"
)

// Mirrors enabled trader presets from web/src/features/builder/presets.ts
func TestFrontendTraderPresetsValidate(t *testing.T) {
	bodies := []json.RawMessage{
		[]byte(`{"name":"Stream Breakout + RSI","symbols":["EUR/USD"],"condition":{"all":[{"left":{"price":{}},"op":"crosses_above","right":{"value":1.085}},{"left":{"indicator":{"name":"rsi","interval":"5min","time_period":14}},"op":"lt","right":{"value":40}}]}}`),
		[]byte(`{"name":"Crypto Momentum","symbols":["BTC/USD"],"condition":{"left":{"price":{}},"op":"crosses_above","right":{"value":90000}}}`),
		[]byte(`{"name":"Daily Trend","symbols":["AAPL"],"condition":{"left":{"price":{}},"op":"gt","right":{"indicator":{"name":"sma","interval":"1day","time_period":20}}}}`),
		[]byte(`{"name":"Valuation & Earnings","symbols":["AAPL"],"condition":{"all":[{"left":{"field":"statistics.valuations_metrics.trailing_pe"},"op":"lt","right":{"value":35}},{"left":{"field":"earnings.earnings.0.surprise_prc"},"op":"gt","right":{"value":0}}]}}`),
		[]byte(`{"name":"Breaking News","symbols":["TSLA"],"condition":{"news":{}}}`),
		// The builder wraps the root in a group before sending.
		[]byte(`{"name":"Breaking News","symbols":["TSLA"],"condition":{"all":[{"news":{}}]}}`),
	}

	for i, raw := range bodies {
		_, _, mode, err := ValidateCreateRule(raw)
		if err != nil {
			t.Fatalf("preset[%d]: %v", i, err)
		}
		if mode == "" {
			t.Fatalf("preset[%d]: empty mode", i)
		}
	}
}
