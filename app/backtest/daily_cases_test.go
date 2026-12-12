package backtest_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/carpick/hackathon-2026-12-12/app/backtest"
	"github.com/carpick/hackathon-2026-12-12/app/engine"
	"github.com/carpick/hackathon-2026-12-12/internal/twelvedata"
)

type dailyCase struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	Rule        struct {
		Name      string          `json:"name"`
		Symbols   []string        `json:"symbols"`
		Condition json.RawMessage `json:"condition"`
	} `json:"rule"`
	Days     int `json:"days"`
	Expected []struct {
		Symbol string `json:"symbol"`
		Date   string `json:"date"`
	} `json:"expected"`
}

func testMarket(t *testing.T) backtest.MarketData {
	t.Helper()
	if key := os.Getenv("TWELVEDATA_API_KEY"); key != "" {
		return twelvedata.NewClient(key)
	}
	fixturePath := filepath.Join("..", "..", "evals", "public_candles.json")
	fx, err := twelvedata.NewFixtureClient(fixturePath)
	if err != nil {
		t.Fatalf("fixture: %v", err)
	}
	return fx
}

func TestPublicDailyCasesFixtureSubset(t *testing.T) {
	if os.Getenv("TWELVEDATA_API_KEY") != "" {
		t.Skip("fixture subset runs without live API")
	}
	runDailyCases(t, testMarket(t), map[string]bool{
		"D01": true, "D04": true, "D08": true, "D09": true, "D10": true, "D12": true,
	})
}

func TestPublicDailyCasesD01D13(t *testing.T) {
	if os.Getenv("TWELVEDATA_API_KEY") == "" {
		t.Skip("TWELVEDATA_API_KEY not set")
	}
	runDailyCases(t, testMarket(t), nil)
}

func runDailyCases(t *testing.T, market backtest.MarketData, only map[string]bool) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "evals", "public_cases.json"))
	if err != nil {
		t.Fatalf("read cases: %v", err)
	}
	var doc struct {
		Daily []dailyCase `json:"daily"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse: %v", err)
	}
	ref := time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC)
	for _, tc := range doc.Daily {
		tc := tc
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
			})
			if err != nil {
				t.Fatal(err)
			}
			assertAlerts(t, got, tc.Expected)
		})
	}
}

func mustJSON(rule any) []byte {
	b, err := json.Marshal(rule)
	if err != nil {
		panic(err)
	}
	return b
}

func assertAlerts(t *testing.T, got []backtest.Alert, expected []struct {
	Symbol string `json:"symbol"`
	Date   string `json:"date"`
}) {
	t.Helper()
	type key struct{ sym, date string }
	want := make([]key, 0, len(expected))
	for _, e := range expected {
		want = append(want, key{e.Symbol, e.Date})
	}
	have := make([]key, 0, len(got))
	for _, a := range got {
		have = append(have, key{a.Symbol, a.TriggeredAt})
	}
	sort.Slice(want, func(i, j int) bool {
		if want[i].sym != want[j].sym {
			return want[i].sym < want[j].sym
		}
		return want[i].date < want[j].date
	})
	sort.Slice(have, func(i, j int) bool {
		if have[i].sym != have[j].sym {
			return have[i].sym < have[j].sym
		}
		return have[i].date < have[j].date
	})
	if len(want) != len(have) {
		t.Fatalf("count %d want %d\ngot %+v", len(have), len(want), have)
	}
	for i := range want {
		if want[i] != have[i] {
			t.Fatalf("at %d want %+v got %+v\nfull got %+v", i, want[i], have[i], have)
		}
	}
}
