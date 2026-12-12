// Command fetchcandles downloads daily candles into evals/public_candles.json.
//
// Usage: TWELVEDATA_API_KEY=... go run ./evals/cmd/fetchcandles
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/carpick/hackathon-2026-12-12/app/indicators"
	"github.com/carpick/hackathon-2026-12-12/internal/twelvedata"
)

var symbols = []string{"AAPL", "MSFT", "SPY", "BTC/USD", "ETH/USD", "EUR/USD", "GBP/USD"}

func main() {
	key := os.Getenv("TWELVEDATA_API_KEY")
	if key == "" {
		fmt.Fprintln(os.Stderr, "TWELVEDATA_API_KEY is required")
		os.Exit(1)
	}
	cl := twelvedata.NewClient(key)
	ctx := context.Background()
	now := time.Now().UTC()
	out := map[string]any{
		"source":  "twelvedata",
		"fetched": now.Format("2006-01-02"),
		"symbols": map[string][]map[string]string{},
	}
	syms := out["symbols"].(map[string][]map[string]string)
	for _, sym := range symbols {
		last := twelvedata.LastClosedDailyDate(now, sym)
		cs, err := cl.DailySeries(ctx, sym, 120, last)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", sym, err)
			os.Exit(1)
		}
		rows := make([]map[string]string, len(cs))
		for i, c := range cs {
			rows[i] = candleRow(c)
		}
		syms[sym] = rows
		fmt.Println("fetched", sym, len(rows), "bars")
	}
	path := filepath.Join("evals", "public_candles.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		panic(err)
	}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		panic(err)
	}
}

func candleRow(c indicators.Candle) map[string]string {
	return map[string]string{
		"datetime": c.Datetime,
		"open":     fmt.Sprintf("%g", c.Open),
		"high":     fmt.Sprintf("%g", c.High),
		"low":      fmt.Sprintf("%g", c.Low),
		"close":    fmt.Sprintf("%g", c.Close),
		"volume":   fmt.Sprintf("%g", c.Volume),
	}
}
