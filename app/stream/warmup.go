package stream

import (
	"context"
	"strings"
	"time"

	"github.com/carpick/hackathon-2026-12-12/app/indicator"
)

const warmupIntervalDelay = 250 * time.Millisecond

// WarmupFetcher loads historical closed bars (oldest-first, with bucket starts) for
// live symbol warm-up. The production implementation is *twelvedata.Client, which
// shares the per-minute credit budget with every other Twelve Data call.
type WarmupFetcher interface {
	FetchClosedBars(ctx context.Context, symbol, interval string, outputsize int) ([]indicator.Bar, error)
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
		sym, ok := s.nextWarmup()
		if !ok {
			select {
			case <-ctx.Done():
				return
			case <-s.warmupStop:
				return
			case <-s.warmupSignal:
			}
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

// nextWarmup pops the oldest pending symbol.
func (s *Service) nextWarmup() (string, bool) {
	s.warmupMu.Lock()
	defer s.warmupMu.Unlock()
	if len(s.warmupOrder) == 0 {
		return "", false
	}
	sym := s.warmupOrder[0]
	s.warmupOrder = s.warmupOrder[1:]
	delete(s.warmupPending, sym)
	return sym, true
}

// enqueueWarmup schedules a symbol for warm-up. Pending symbols are de-duplicated
// and never dropped, however many rules are created at once.
func (s *Service) enqueueWarmup(symbol string) {
	if s.warmup == nil || strings.HasPrefix(symbol, "EVAL:") {
		return
	}
	if !s.shards[shardFor(symbol)].symbolNeedsWarmup(symbol) {
		return
	}
	s.warmupMu.Lock()
	if _, ok := s.warmupPending[symbol]; ok {
		s.warmupMu.Unlock()
		return
	}
	s.warmupPending[symbol] = struct{}{}
	s.warmupOrder = append(s.warmupOrder, symbol)
	s.warmupMu.Unlock()
	select {
	case s.warmupSignal <- struct{}{}:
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
		bars, err := s.warmup.FetchClosedBars(ctx, symbol, iv, indicator.CloseRingCapacity)
		if err != nil {
			if s.log != nil {
				s.log.Warn("warmup failed", "symbol", symbol, "interval", iv, "err", err)
			}
			continue
		}
		if len(bars) == 0 {
			continue
		}
		s.shards[shardFor(symbol)].applyWarmup(symbol, iv, bars, specs)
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
