package twelvedata

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"sync"

	"github.com/carpick/hackathon-2026-12-12/app/indicators"
)

// FixtureClient serves candles from evals/public_candles.json for tests.
type FixtureClient struct {
	mu      sync.Mutex
	bySym   map[string][]indicators.Candle
	calls   map[string]int
	baseDir string
}

func NewFixtureClient(path string) (*FixtureClient, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Symbols map[string][]map[string]string `json:"symbols"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, err
	}
	by := make(map[string][]indicators.Candle, len(doc.Symbols))
	for sym, rows := range doc.Symbols {
		cs := make([]indicators.Candle, 0, len(rows))
		for _, row := range rows {
			c, err := indicators.ParseTwelveDataBar(row)
			if err != nil {
				return nil, err
			}
			cs = append(cs, c)
		}
		by[sym] = cs
	}
	return &FixtureClient{
		bySym:   by,
		calls:   make(map[string]int),
		baseDir: filepath.Dir(path),
	}, nil
}

func (f *FixtureClient) DailySeries(_ context.Context, symbol string, outputsize int, lastClosed string) ([]indicators.Candle, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls[symbol]++
	all, ok := f.bySym[symbol]
	if !ok {
		return nil, nil
	}
	filtered := all
	if lastClosed != "" {
		closed := make([]indicators.Candle, 0, len(all))
		for _, c := range all {
			if c.Datetime <= lastClosed {
				closed = append(closed, c)
			}
		}
		filtered = closed
	}
	if outputsize <= 0 || outputsize >= len(filtered) {
		return append([]indicators.Candle(nil), filtered...), nil
	}
	start := len(filtered) - outputsize
	return append([]indicators.Candle(nil), filtered[start:]...), nil
}

func (f *FixtureClient) FetchJSON(context.Context, string, url.Values) ([]byte, error) {
	return nil, nil
}

func (f *FixtureClient) SymbolCalls(symbol string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[symbol]
}
