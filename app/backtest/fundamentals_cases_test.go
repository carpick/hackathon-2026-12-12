package backtest_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/carpick/hackathon-2026-12-12/app/backtest"
	"github.com/carpick/hackathon-2026-12-12/app/engine"
	"github.com/carpick/hackathon-2026-12-12/internal/twelvedata"
)

func TestPublicFundamentalsCases(t *testing.T) {
	if os.Getenv("TWELVEDATA_API_KEY") == "" {
		t.Skip("TWELVEDATA_API_KEY not set")
	}
	market := twelvedata.NewClient(os.Getenv("TWELVEDATA_API_KEY"))
	runFundamentalsCases(t, market, nil)
}

func TestFundamentalsF03ETFUndefined(t *testing.T) {
	if os.Getenv("TWELVEDATA_API_KEY") != "" {
		t.Skip("offline ETF fixture test")
	}
	fixturePath := filepath.Join("..", "..", "evals", "public_candles.json")
	fx, err := twelvedata.NewFixtureClient(fixturePath)
	if err != nil {
		t.Fatal(err)
	}
	runFundamentalsCases(t, fx, map[string]bool{"F03": true})
}

func runFundamentalsCases(t *testing.T, market backtest.MarketData, only map[string]bool) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "evals", "public_cases.json"))
	if err != nil {
		t.Fatalf("read cases: %v", err)
	}
	var doc struct {
		Fundamentals []dailyCase `json:"fundamentals"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse: %v", err)
	}
	ref := time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC)
	var fields backtest.FieldData
	if fd, ok := market.(backtest.FieldData); ok {
		fields = fd
	}
	for _, tc := range doc.Fundamentals {
		if only != nil && !only[tc.ID] {
			continue
		}
		t.Run(tc.ID, func(t *testing.T) {
			_, cond, _, err := engine.ValidateCreateRule(mustJSON(tc.Rule))
			if err != nil {
				t.Fatalf("validate: %v", err)
			}
			got, err := backtest.Run(context.Background(), backtest.Rule{
				Symbols:   tc.Rule.Symbols,
				Condition: cond,
			}, backtest.Options{
				Days:   tc.Days,
				Now:    ref,
				Market: market,
				Fields: fields,
			})
			if err != nil {
				t.Fatal(err)
			}
			assertAlerts(t, got, tc.Expected)
		})
	}
}

func TestFundamentalsAnyBranchStillFires(t *testing.T) {
	fixturePath := filepath.Join("..", "..", "evals", "public_candles.json")
	fx, err := twelvedata.NewFixtureClient(fixturePath)
	if err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"name":"any","symbols":["SPY"],"condition":{"any":[{"left":{"field":"earnings.earnings.0.surprise_prc"},"op":"gt","right":{"value":0}},{"left":{"price":{}},"op":"gt","right":{"value":0}}]}}`)
	_, cond, _, err := engine.ValidateCreateRule(raw)
	if err != nil {
		t.Fatal(err)
	}
	got, err := backtest.Run(context.Background(), backtest.Rule{Symbols: []string{"SPY"}, Condition: cond}, backtest.Options{
		Days:   5,
		Now:    time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC),
		Market: fx,
		Fields: fx,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 {
		t.Fatal("expected price branch to fire for ETF")
	}
}
