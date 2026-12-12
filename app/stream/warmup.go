package stream

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/carpick/hackathon-2026-12-12/app/indicator"
)

const warmupIntervalDelay = 250 * time.Millisecond

// WarmupFetcher loads historical closed bars for live symbol warm-up.
type WarmupFetcher interface {
	FetchClosedCloses(ctx context.Context, symbol, interval string, outputsize int) ([]float64, error)
}

type HTTPWarmupFetcher struct {
	APIKey string
	Client *http.Client
}

func NewHTTPWarmupFetcher(apiKey string) *HTTPWarmupFetcher {
	return &HTTPWarmupFetcher{
		APIKey: strings.TrimSpace(apiKey),
		Client: &http.Client{Timeout: 20 * time.Second},
	}
}

func (f *HTTPWarmupFetcher) FetchClosedCloses(ctx context.Context, symbol, interval string, outputsize int) ([]float64, error) {
	if f == nil || f.APIKey == "" {
		return nil, nil
	}
	if strings.HasPrefix(symbol, "EVAL:") {
		return nil, nil
	}
	if outputsize <= 0 {
		outputsize = indicator.CloseRingCapacity
	}
	if outputsize > indicator.CloseRingCapacity {
		outputsize = indicator.CloseRingCapacity
	}
	q := url.Values{}
	q.Set("symbol", symbol)
	q.Set("interval", interval)
	q.Set("outputsize", strconv.Itoa(outputsize))
	q.Set("timezone", "UTC")
	q.Set("apikey", f.APIKey)
	u := "https://api.twelvedata.com/time_series?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := f.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("time_series status %d", resp.StatusCode)
	}
	var parsed struct {
		Status  string `json:"status"`
		Message string `json:"message"`
		Values  []struct {
			Close string `json:"close"`
		} `json:"values"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	if parsed.Status == "error" {
		if parsed.Message != "" {
			return nil, fmt.Errorf("time_series: %s", parsed.Message)
		}
		return nil, fmt.Errorf("time_series: api error")
	}
	if len(parsed.Values) == 0 {
		return nil, nil
	}
	vals := parsed.Values
	if len(vals) > 1 {
		vals = vals[1:]
	} else {
		return nil, nil
	}
	closes := make([]float64, 0, len(vals))
	for i := len(vals) - 1; i >= 0; i-- {
		fv, err := strconv.ParseFloat(vals[i].Close, 64)
		if err != nil {
			continue
		}
		closes = append(closes, fv)
	}
	if len(closes) > indicator.CloseRingCapacity {
		closes = closes[len(closes)-indicator.CloseRingCapacity:]
	}
	return closes, nil
}

func (s *Service) SetWarmupFetcher(f WarmupFetcher) {
	s.warmup = f
}

func (s *Service) startWarmupLoop(ctx context.Context) {
	if s.warmup == nil {
		return
	}
	s.warmupWG.Add(1)
	go func() {
		defer s.warmupWG.Done()
		s.runWarmupQueue(ctx)
	}()
}

func (s *Service) runWarmupQueue(ctx context.Context) {
	tick := time.NewTicker(warmupIntervalDelay)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.warmupStop:
			return
		case sym := <-s.warmupQueue:
			if sym == "" {
				continue
			}
			_ = s.warmupSymbolSync(ctx, sym)
			select {
			case <-tick.C:
			case <-ctx.Done():
				return
			case <-s.warmupStop:
				return
			}
		}
	}
}

func (s *Service) enqueueWarmup(symbol string) {
	if s.warmup == nil || strings.HasPrefix(symbol, "EVAL:") {
		return
	}
	if !s.shards[shardFor(symbol)].symbolNeedsWarmup(symbol) {
		return
	}
	select {
	case s.warmupQueue <- symbol:
	default:
	}
}

func (s *Service) warmupSymbolSync(ctx context.Context, symbol string) error {
	idx := s.index.load()
	if _, ok := idx.NeedsIntraday[symbol]; !ok {
		return nil
	}
	specs := idx.IndicatorSpecs[symbol]
	for _, iv := range indicator.StreamIntervals {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		closes, err := s.warmup.FetchClosedCloses(ctx, symbol, iv, indicator.CloseRingCapacity)
		if err != nil {
			if s.log != nil {
				s.log.Warn("warmup failed", "symbol", symbol, "interval", iv, "err", err)
			}
			continue
		}
		if len(closes) == 0 {
			continue
		}
		s.shards[shardFor(symbol)].applyWarmup(symbol, iv, closes, specs)
	}
	return nil
}

func (s *Service) WarmupSymbol(ctx context.Context, symbol string) error {
	return s.warmupSymbolSync(ctx, symbol)
}

func (s *Service) WarmupLiveSymbols(ctx context.Context) {
	idx := s.index.load()
	for sym := range idx.NeedsIntraday {
		if strings.HasPrefix(sym, "EVAL:") {
			continue
		}
		s.enqueueWarmup(sym)
	}
}

// IntervalCloseCountForTest exposes closed-bar depth for integration tests.
func (s *Service) IntervalCloseCountForTest(symbol, interval string) int {
	return s.shards[shardFor(symbol)].intervalCloseCount(symbol, interval)
}
