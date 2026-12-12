package server_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/carpick/hackathon-2026-12-12/internal/testutil"
)

func TestBacktestD01Fixture(t *testing.T) {
	if os.Getenv("TWELVEDATA_API_KEY") != "" {
		t.Skip("integration uses live API in app/backtest")
	}
	h := testutil.NewHarness(t)
	body := `{"name":"D01","symbols":["AAPL"],"condition":{"left":{"price":{}},"op":"crosses_above","right":{"value":355}}}`
	ruleID := postRule(t, h, "u", body)
	raw := getRaw(t, h.Server.URL+"/users/u/rules/"+ruleID+"/backtest?days=30")
	if !strings.Contains(raw, "2026-11-11") {
		t.Fatalf("expected Nov 11 alert got %s", raw)
	}
	var out struct {
		Alerts []struct {
			TriggeredAt string `json:"triggered_at"`
		} `json:"alerts"`
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Alerts) != 3 {
		t.Fatalf("want 3 alerts got %d %s", len(out.Alerts), raw)
	}
}

func TestFixtureFilePresent(t *testing.T) {
	p := filepath.Join("..", "..", "evals", "public_candles.json")
	if _, err := os.Stat(p); err != nil {
		t.Fatal(err)
	}
}

func TestBacktestDaysValidation(t *testing.T) {
	h := testutil.NewHarness(t)
	body := `{"name":"r","symbols":["AAPL"],"condition":{"left":{"price":{}},"op":"gt","right":{"value":0}}}`
	ruleID := postRule(t, h, "u", body)
	resp, err := http.Get(h.Server.URL + "/users/u/rules/" + ruleID + "/backtest?days=0")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status %d", resp.StatusCode)
	}
	assertErrorJSON(t, resp)
}
