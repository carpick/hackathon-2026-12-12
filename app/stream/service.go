package stream

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	alertrepo "github.com/carpick/hackathon-2026-12-12/app/alert/repository"
	"github.com/carpick/hackathon-2026-12-12/app/engine"
	rulerepo "github.com/carpick/hackathon-2026-12-12/app/rule/repository"
	streamrepo "github.com/carpick/hackathon-2026-12-12/app/stream/repository"
	"github.com/carpick/hackathon-2026-12-12/internal/timefmt"
)

// Service runs the unified tick evaluation pipeline.
type Service struct {
	log       *slog.Logger
	stateRepo stateStore
	alertRepo *alertrepo.Repository
	ruleRepo  *rulerepo.Repository

	index  indexHolder
	shards []*shard
	commit *committer
	evalMu sync.Mutex
	clock  atomic.Pointer[func() time.Time]
	warmup WarmupFetcher

	indexMu     sync.RWMutex
	subscribers []func(live map[string]struct{})

	warmupStop    chan struct{}
	warmupSignal  chan struct{}
	warmupMu      sync.Mutex
	warmupPending map[string]struct{}
	warmupOrder   []string
	warmupWG      sync.WaitGroup
}

func NewService(log *slog.Logger, stateRepo stateStore, alertRepo *alertrepo.Repository, ruleRepo *rulerepo.Repository) *Service {
	s := &Service{
		log:       log,
		stateRepo: stateRepo,
		alertRepo: alertRepo,
		ruleRepo:  ruleRepo,
	}
	s.SetClock(time.Now)
	s.shards = make([]*shard, shardCount)
	for i := range s.shards {
		s.shards[i] = newShard()
	}
	s.commit = newCommitter(stateRepo, alertRepo, log, s.now)
	s.warmupStop = make(chan struct{})
	s.warmupSignal = make(chan struct{}, 1)
	s.warmupPending = make(map[string]struct{})
	return s
}

func (s *Service) SetClock(f func() time.Time) {
	s.clock.Store(&f)
}

func (s *Service) now() time.Time {
	return (*s.clock.Load())().UTC()
}

// stampDetected sets detected_at at commit time. Every write goes through the single
// writer connection, so commit order equals detected_at order and `since` pollers never
// see an alert appear behind their cursor. detected_at is never before triggered_at.
func stampDetected(alerts []alertrepo.Alert, now time.Time) {
	for i := range alerts {
		d := now
		if trig, err := timefmt.ParseRFC3339(alerts[i].TriggeredAt); err == nil && d.Before(trig) {
			d = trig
		}
		alerts[i].DetectedAt = timefmt.FormatUTC(d)
	}
}

// Bootstrap loads stream rules and persisted state before serving traffic.
func (s *Service) Bootstrap(ctx context.Context) error {
	rules, err := s.ruleRepo.ListByMode(ctx, engine.ModeStream)
	if err != nil {
		return err
	}
	idx, err := buildIndex(rules)
	if err != nil {
		return err
	}
	s.indexMu.Lock()
	s.index.store(idx)
	s.indexMu.Unlock()
	s.notifyIndexWatchers(idx.LiveSymbols)

	syms, err := s.stateRepo.LoadSymbolStates(ctx)
	if err != nil {
		return err
	}
	for _, st := range syms {
		specs := idx.IndicatorSpecs[st.Symbol]
		if err := s.shards[shardFor(st.Symbol)].loadSymbol(st.Symbol, st.LastTickTS, st.Snapshot, specs); err != nil {
			return err
		}
	}
	states, err := s.stateRepo.LoadRuleStates(ctx)
	if err != nil {
		return err
	}
	for _, rs := range states {
		s.shards[shardFor(rs.Symbol)].loadMatched(rs.RuleID, rs.Symbol, rs.Matched)
	}
	s.startWarmupLoop(ctx)
	s.WarmupLiveSymbols(ctx)
	return nil
}

func (s *Service) Close() {
	select {
	case <-s.warmupStop:
	default:
		close(s.warmupStop)
	}
	s.warmupWG.Wait()
	if s.commit != nil {
		s.commit.stopAndFlush()
	}
	for _, sh := range s.shards {
		sh.close()
	}
}

func (s *Service) OnIndexChange(fn func(live map[string]struct{})) {
	s.indexMu.Lock()
	s.subscribers = append(s.subscribers, fn)
	live := s.index.load().LiveSymbols
	s.indexMu.Unlock()
	fn(cloneSymbolSet(live))
}

func (s *Service) notifyIndexWatchers(live map[string]struct{}) {
	cp := cloneSymbolSet(live)
	s.indexMu.RLock()
	subs := append([]func(map[string]struct{}){}, s.subscribers...)
	s.indexMu.RUnlock()
	for _, fn := range subs {
		fn(cp)
	}
}

func cloneSymbolSet(in map[string]struct{}) map[string]struct{} {
	cp := make(map[string]struct{}, len(in))
	for k := range in {
		cp[k] = struct{}{}
	}
	return cp
}

func (s *Service) LiveSymbols() map[string]struct{} {
	s.indexMu.RLock()
	idx := s.index.load()
	s.indexMu.RUnlock()
	return cloneSymbolSet(idx.LiveSymbols)
}

func (s *Service) OnRuleCreated(ctx context.Context, rule rulerepo.Rule) error {
	if rule.Mode != engine.ModeStream {
		return nil
	}
	cond, err := engine.ParseStoredCondition(rule.Condition)
	if err != nil {
		return err
	}
	s.indexMu.Lock()
	cur := s.index.load()
	next := cur
	for _, sym := range rule.Symbols {
		cr := &CompiledRule{RuleID: rule.RuleID, UserID: rule.UserID, Symbol: sym, Condition: cond}
		next = cloneIndexAdd(next, cr)
	}
	s.index.store(next)
	live := cloneSymbolSet(next.LiveSymbols)
	s.indexMu.Unlock()
	s.notifyIndexWatchers(live)
	for _, sym := range rule.Symbols {
		if !strings.HasPrefix(sym, "EVAL:") {
			s.enqueueWarmup(sym)
		}
	}
	return nil
}

func (s *Service) OnRuleDeleted(ctx context.Context, ruleID string) error {
	s.indexMu.Lock()
	cur := s.index.load()
	next := cloneIndexRemoveRule(cur, ruleID)
	s.index.store(next)
	live := cloneSymbolSet(next.LiveSymbols)
	s.indexMu.Unlock()

	for _, sh := range s.shards {
		sh.removeRule(ruleID)
	}
	// Drop queued (not yet committed) live writes so they cannot resurrect rule_states.
	s.commit.dropRule(ruleID)
	if err := s.stateRepo.DeleteRuleStatesByRuleID(ctx, ruleID); err != nil {
		return err
	}
	s.notifyIndexWatchers(live)
	return nil
}

// ProcessEvalBatch validates and processes ticks synchronously (POST /eval/ticks).
func (s *Service) ProcessEvalBatch(ctx context.Context, ticks []Tick) (int, error) {
	s.evalMu.Lock()
	defer s.evalMu.Unlock()

	if err := s.validateBatch(ticks); err != nil {
		return 0, err
	}
	idx := s.index.load()
	now := s.now()

	// Snapshot only the symbols in this batch: a rollback must not touch state that
	// concurrent live ticks wrote for other symbols sharing the same shard.
	bySym := make(map[int]map[string]struct{})
	for _, tick := range ticks {
		si := shardFor(tick.Symbol)
		if bySym[si] == nil {
			bySym[si] = make(map[string]struct{})
		}
		bySym[si][tick.Symbol] = struct{}{}
	}
	shardSnaps := make(map[int]shardSnapshot, len(bySym))
	for si, syms := range bySym {
		shardSnaps[si] = s.shards[si].snapshot(syms)
	}

	var results []tickResult
	for _, tick := range ticks {
		res := s.shards[shardFor(tick.Symbol)].processSync(tick, idx, now, false)
		results = append(results, res)
	}

	restore := func() {
		for si, snap := range shardSnaps {
			s.shards[si].restore(snap)
		}
	}

	err := s.stateRepo.WithTx(ctx, func(tx *sql.Tx) error {
		var batch streamrepo.PersistBatch
		var alerts []alertrepo.Alert
		for _, res := range results {
			if res.symbolUpdate != nil {
				batch.Symbols = append(batch.Symbols, *res.symbolUpdate)
			}
			batch.RuleState = append(batch.RuleState, res.ruleUpdates...)
			alerts = append(alerts, res.alerts...)
		}
		stampDetected(alerts, s.now())
		for _, a := range alerts {
			if _, err := insertAlertTx(ctx, tx, a); err != nil {
				return err
			}
		}
		return s.stateRepo.CommitBatch(ctx, tx, batch)
	})
	if err != nil {
		restore()
		return 0, err
	}
	return len(ticks), nil
}

// ProcessLiveTick feeds the live WebSocket path (group-committed persistence).
func (s *Service) ProcessLiveTick(tick Tick) {
	idx := s.index.load()
	now := s.now()
	res := s.shards[shardFor(tick.Symbol)].processSync(tick, idx, now, true)
	s.commit.enqueue(res)
}

func (s *Service) validateBatch(ticks []Tick) error {
	lastBySym := make(map[string]time.Time)
	for i, tick := range ticks {
		if tick.Symbol == "" {
			return &ValidationError{Message: fmt.Sprintf("ticks[%d]: symbol must not be empty", i)}
		}
		if !isFinite(tick.Price) {
			return &ValidationError{Message: fmt.Sprintf("ticks[%d]: price must be finite", i)}
		}
		ts := tick.Timestamp.UTC()
		if tick.Timestamp.IsZero() {
			return &ValidationError{Message: fmt.Sprintf("ticks[%d]: invalid timestamp", i)}
		}
		if prev, ok := lastBySym[tick.Symbol]; ok {
			if ts.Before(prev) {
				return &ValidationError{Message: fmt.Sprintf("ticks[%d]: out-of-order timestamp for %s", i, tick.Symbol)}
			}
		}
		if persisted, ok := s.shards[shardFor(tick.Symbol)].lastTickTS(tick.Symbol); ok {
			pt, err := timefmt.ParseRFC3339(persisted)
			if err != nil {
				return &ValidationError{Message: fmt.Sprintf("ticks[%d]: corrupted persisted state", i)}
			}
			if ts.Before(pt) {
				return &ValidationError{Message: fmt.Sprintf("ticks[%d]: out-of-order timestamp for %s", i, tick.Symbol)}
			}
		}
		lastBySym[tick.Symbol] = ts
	}
	return nil
}

func isFinite(f float64) bool {
	return !math.IsNaN(f) && !math.IsInf(f, 0)
}
