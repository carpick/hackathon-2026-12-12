package backtest_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/carpick/hackathon-2026-12-12/app/backtest"
	"github.com/carpick/hackathon-2026-12-12/app/engine"
	"github.com/carpick/hackathon-2026-12-12/app/indicators"
)

type stubMarket map[string][]indicators.Candle

func (m stubMarket) DailySeries(_ context.Context, symbol string, outputsize int, lastClosed string) ([]indicators.Candle, error) {
	all := m[symbol]
	if lastClosed != "" {
		end := 0
		for i, c := range all {
			if c.Datetime <= lastClosed {
				end = i + 1
			}
		}
		all = all[:end]
	}
	if outputsize > 0 && outputsize < len(all) {
		all = all[len(all)-outputsize:]
	}
	return append([]indicators.Candle(nil), all...), nil
}

func TestRunEmptyAlertsJSONSlice(t *testing.T) {
	cond := mustCond(t, map[string]any{
		"name":    "t",
		"symbols": []string{"X"},
		"condition": map[string]any{
			"left":  map[string]any{"price": map[string]any{}},
			"op":    "gt",
			"right": map[string]any{"value": 1e9},
		},
	})
	got, err := backtest.Run(context.Background(), backtest.Rule{
		Symbols:   []string{"X"},
		Condition: cond,
	}, backtest.Options{
		Days: 2,
		Now:  time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC),
		Market: stubMarket{"X": []indicators.Candle{
			{Datetime: "2026-01-08", Close: 10},
			{Datetime: "2026-01-09", Close: 10},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got == nil {
		t.Fatal("want non-nil empty slice")
	}
	if len(got) != 0 {
		t.Fatalf("want no alerts, got %+v", got)
	}
	b, err := json.Marshal(map[string]any{"alerts": got})
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"alerts":[]}` {
		t.Fatalf("marshal: %s", b)
	}
}

func TestLevelAlreadyTrueDoesNotRefireNextDay(t *testing.T) {
	cond := mustCond(t, map[string]any{
		"name":    "t",
		"symbols": []string{"X"},
		"condition": map[string]any{
			"left":  map[string]any{"price": map[string]any{}},
			"op":    "gt",
			"right": map[string]any{"value": 5},
		},
	})
	got, err := backtest.Run(context.Background(), backtest.Rule{
		Symbols:   []string{"X"},
		Condition: cond,
	}, backtest.Options{
		Days: 2,
		Now:  time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC),
		Market: stubMarket{"X": []indicators.Candle{
			{Datetime: "2026-01-07", Close: 10},
			{Datetime: "2026-01-08", Close: 10},
			{Datetime: "2026-01-09", Close: 10},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("level true before window should not alert on day 2, got %+v", got)
	}
}

func TestCrossCanFireOnFirstWindowDay(t *testing.T) {
	cond := mustCond(t, map[string]any{
		"name":    "t",
		"symbols": []string{"X"},
		"condition": map[string]any{
			"left":  map[string]any{"price": map[string]any{}},
			"op":    "crosses_above",
			"right": map[string]any{"value": 15},
		},
	})
	got, err := backtest.Run(context.Background(), backtest.Rule{
		Symbols:   []string{"X"},
		Condition: cond,
	}, backtest.Options{
		Days: 1,
		Now:  time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC),
		Market: stubMarket{"X": []indicators.Candle{
			{Datetime: "2026-01-08", Close: 10},
			{Datetime: "2026-01-09", Close: 20},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].TriggeredAt != "2026-01-09" {
		t.Fatalf("want cross on first window day, got %+v", got)
	}
}

func mustCond(t *testing.T, rule map[string]any) engine.Condition {
	t.Helper()
	b, err := json.Marshal(rule)
	if err != nil {
		t.Fatal(err)
	}
	_, cond, _, err := engine.ValidateCreateRule(b)
	if err != nil {
		t.Fatal(err)
	}
	return cond
}
