package twelvedata

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/carpick/hackathon-2026-12-12/app/indicators"
)

// FixtureClient serves candles from evals/public_candles.json for tests.
type FixtureClient struct {
	mu          sync.Mutex
	bySym       map[string][]indicators.Candle
	calls       map[string]int
	fundamental map[string]map[string][]byte // symbol -> endpoint -> json
	news        map[string][]byte
	baseDir     string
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
	// Minimal ETF bars for fundamentals undefined-path tests.
	by["SPY"] = []indicators.Candle{
		{Datetime: "2026-12-09", Open: 100, High: 100, Low: 100, Close: 100, Volume: 1},
		{Datetime: "2026-12-10", Open: 101, High: 101, Low: 101, Close: 101, Volume: 1},
	}
	f := &FixtureClient{
		bySym:   by,
		calls:   make(map[string]int),
		baseDir: filepath.Dir(path),
		fundamental: map[string]map[string][]byte{
			"AAPL": {
				"/earnings": []byte(`{"meta":{"symbol":"AAPL"},"earnings":[{"date":"2026-11-02","eps_estimate":1.98,"eps_actual":2.1,"surprise_prc":6.06},{"date":"2026-07-30","eps_estimate":1.89,"eps_actual":2.02,"surprise_prc":6.88}],"status":"ok"}`),
			},
			"MSFT": {
				"/earnings": []byte(`{"meta":{"symbol":"MSFT"},"earnings":[{"date":"2026-10-30","eps_estimate":3.66,"eps_actual":3.72,"surprise_prc":1.64}],"status":"ok"}`),
			},
			"SPY": {
				"/earnings": []byte(`{"status":"error","code":404,"message":"not available"}`),
			},
		},
		news: map[string][]byte{
			"AAPL": []byte(`{"data":[{"id":"n1","title":"Apple launches new product","summary":"A big launch event","url":"https://example.com/aapl-1","published_at":"2026-12-10T14:00:00Z"}]}`),
		},
	}
	// Optional evals/public_fundamentals.json overlay.
	extra := filepath.Join(f.baseDir, "public_fundamentals.json")
	if raw, err := os.ReadFile(extra); err == nil {
		var fx struct {
			Symbols map[string]map[string]json.RawMessage `json:"symbols"`
		}
		if json.Unmarshal(raw, &fx) == nil {
			for sym, endpoints := range fx.Symbols {
				if f.fundamental[sym] == nil {
					f.fundamental[sym] = map[string][]byte{}
				}
				for ep, body := range endpoints {
					if ep == "" {
						continue
					}
					if !strings.HasPrefix(ep, "/") {
						ep = "/" + ep
					}
					f.fundamental[sym][ep] = append([]byte(nil), body...)
				}
			}
		}
	}
	return f, nil
}

func (f *FixtureClient) DailySeries(_ context.Context, symbol string, outputsize int, lastClosed string) ([]indicators.Candle, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls[symbol+"|daily"]++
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

func (f *FixtureClient) FetchJSON(_ context.Context, endpoint string, params url.Values) ([]byte, error) {
	symbol := params.Get("symbol")
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls[symbol+"|json|"+endpoint]++
	if eps, ok := f.fundamental[symbol]; ok {
		if b, ok := eps[endpoint]; ok {
			return append([]byte(nil), b...), nil
		}
	}
	return nil, nil
}

func (f *FixtureClient) ResolveField(ctx context.Context, symbol, fieldRef string) (float64, bool, error) {
	endpoint, segments, ok := ParseFieldRef(fieldRef)
	if !ok {
		return 0, false, nil
	}
	raw, err := f.FetchJSON(ctx, endpoint, url.Values{"symbol": {symbol}})
	if err != nil || len(raw) == 0 {
		return 0, false, err
	}
	if PayloadIsAPIError(raw) {
		return 0, false, nil
	}
	v, ok := ResolveNumeric(raw, segments)
	return v, ok, nil
}

func (f *FixtureClient) FetchNews(_ context.Context, symbol string) ([]Article, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls[symbol+"|news"]++
	raw, ok := f.news[symbol]
	if !ok {
		return nil, nil
	}
	return ParseNewsArticles(raw)
}

func (f *FixtureClient) NewsDisabled() bool { return false }

func (f *FixtureClient) SymbolCalls(symbol string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[symbol+"|daily"]
}

func (f *FixtureClient) NeedCalls(key string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[key]
}
