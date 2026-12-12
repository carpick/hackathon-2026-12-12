package twelvedata

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/carpick/hackathon-2026-12-12/app/indicator"
)

// FetchClosedBars loads recent closed intraday bars (oldest-first, with bucket starts)
// for stream indicator warm-up. It is uncached and spends credits through the shared
// per-minute budget. The newest bar returned by /time_series is still forming and is
// dropped.
func (c *Client) FetchClosedBars(ctx context.Context, symbol, interval string, outputsize int) ([]indicator.Bar, error) {
	if strings.HasPrefix(symbol, "EVAL:") {
		return nil, nil
	}
	if outputsize <= 0 || outputsize > indicator.CloseRingCapacity {
		outputsize = indicator.CloseRingCapacity
	}
	params := url.Values{}
	params.Set("symbol", symbol)
	params.Set("interval", interval)
	params.Set("outputsize", strconv.Itoa(outputsize))
	params.Set("timezone", "UTC")
	params.Set("apikey", c.apiKey)
	raw, err := c.doRequest(ctx, "/time_series", params, 1)
	if err != nil {
		return nil, err
	}
	return parseIntradayBars(raw)
}

func parseIntradayBars(raw []byte) ([]indicator.Bar, error) {
	var parsed struct {
		Status  string `json:"status"`
		Message string `json:"message"`
		Values  []struct {
			Datetime string `json:"datetime"`
			Close    string `json:"close"`
		} `json:"values"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	if parsed.Status == "error" {
		if parsed.Message != "" {
			return nil, fmt.Errorf("time_series: %s", parsed.Message)
		}
		return nil, fmt.Errorf("time_series: api error")
	}
	if len(parsed.Values) < 2 {
		return nil, nil
	}
	vals := parsed.Values[1:] // newest-first; [0] is the forming bar
	out := make([]indicator.Bar, 0, len(vals))
	for i := len(vals) - 1; i >= 0; i-- {
		start, err := parseBarTime(vals[i].Datetime)
		if err != nil {
			continue
		}
		cl, err := strconv.ParseFloat(vals[i].Close, 64)
		if err != nil {
			continue
		}
		out = append(out, indicator.Bar{Start: start, Close: cl})
	}
	return out, nil
}

func parseBarTime(s string) (time.Time, error) {
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02T15:04:05Z07:00", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, strings.TrimSpace(s), time.UTC); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("unsupported bar datetime %q", s)
}
