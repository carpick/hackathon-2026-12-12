package stream

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"sync"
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
	stateRepo *streamrepo.Repository
	alertRepo *alertrepo.Repository
	ruleRepo  *rulerepo.Repository

	index   indexHolder
	shards  []*shard
	commit  *committer
	evalMu  sync.Mutex
	nowFunc func() time.Time
	warmup  WarmupFetcher

	indexMu     sync.RWMutex
	subscribers []func(live map[string]struct{})
}

func NewService(log *slog.Logger, stateRepo *streamrepo.Repository, alertRepo *alertrepo.Repository, ruleRepo *rulerepo.Repository) *Service {
	s := &Service{
		log:       log,
		stateRepo: stateRepo,
		alertRepo: alertRepo,
		ruleRepo:  ruleRepo,
		nowFunc:   time.Now,
	}
	s.shards = make([]*shard, shardCount)
	for i := range s.shards {
		s.shards[i] = newShard()
	}
	s.commit = newCommitter(stateRepo, alertRepo, log)
	return s
}

func (s *Service) SetClock(f func() time.Time) {
	s.nowFunc = f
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
	s.index.store(idx)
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
	s.WarmupLiveSymbols(ctx)
	return nil
}

func (s *Service) Close() {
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
	s.indexMu.Unlock()
	fn(s.index.load().LiveSymbols)
}

func (s *Service) notifyIndexWatchers(live map[string]struct{}) {
	cp := make(map[string]struct{}, len(live))
	for k := range live {
		cp[k] = struct{}{}
	}
	s.indexMu.RLock()
	defer s.indexMu.RUnlock()
	for _, fn := range s.subscribers {
		fn(cp)
	}
}

func (s *Service) LiveSymbols() map[string]struct{} {
	idx := s.index.load()
	cp := make(map[string]struct{}, len(idx.LiveSymbols))
	for k := range idx.LiveSymbols {
		cp[k] = struct{}{}
	}
	return cp
}

func (s *Service) OnRuleCreated(ctx context.Context, rule rulerepo.Rule) error {
	if rule.Mode != engine.ModeStream {
		return nil
	}
	cond, err := engine.ParseStoredCondition(rule.Condition)
	if err != nil {
		return err
	}
	cur := s.index.load()
	next := cur
	for _, sym := range rule.Symbols {
		cr := &CompiledRule{RuleID: rule.RuleID, UserID: rule.UserID, Symbol: sym, Condition: cond}
		next = cloneIndexAdd(next, cr)
	}
	s.index.store(next)
	s.notifyIndexWatchers(next.LiveSymbols)
	for _, sym := range rule.Symbols {
		if !strings.HasPrefix(sym, "EVAL:") {
			go func(sym string) {
				_ = s.WarmupSymbol(context.Background(), sym)
			}(sym)
		}
	}
	return nil
}

func (s *Service) OnRuleDeleted(ctx context.Context, ruleID string) error {
	cur := s.index.load()
	next := cloneIndexRemoveRule(cur, ruleID)
	s.index.store(next)
	s.notifyIndexWatchers(next.LiveSymbols)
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
	now := s.nowFunc().UTC()

	var results []tickResult
	for _, tick := range ticks {
		res := s.shards[shardFor(tick.Symbol)].processSync(tick, idx, now)
		results = append(results, res)
	}

	err := s.stateRepo.WithTx(ctx, func(tx *sql.Tx) error {
		var batch streamrepo.PersistBatch
		for _, res := range results {
			if res.symbolUpdate != nil {
				batch.Symbols = append(batch.Symbols, *res.symbolUpdate)
			}
			batch.RuleState = append(batch.RuleState, res.ruleUpdates...)
			for _, a := range res.alerts {
				if _, err := insertAlertTx(ctx, tx, a); err != nil {
					return err
				}
			}
		}
		return s.stateRepo.CommitBatch(ctx, tx, batch)
	})
	if err != nil {
		return 0, err
	}
	return len(ticks), nil
}

// ProcessLiveTick feeds the live WebSocket path (group-committed persistence).
func (s *Service) ProcessLiveTick(tick Tick) {
	idx := s.index.load()
	now := s.nowFunc().UTC()
	res := s.shards[shardFor(tick.Symbol)].processSync(tick, idx, now)
	s.commit.enqueue(res)
}

func (s *Service) validateBatch(ticks []Tick) error {
	lastBySym := make(map[string]time.Time)
	for i, tick := range ticks {
		if tick.Symbol == "" {
			return fmt.Errorf("ticks[%d]: symbol must not be empty", i)
		}
		if !isFinite(tick.Price) {
			return fmt.Errorf("ticks[%d]: price must be finite", i)
		}
		ts := tick.Timestamp.UTC()
		if tick.Timestamp.IsZero() {
			return fmt.Errorf("ticks[%d]: invalid timestamp", i)
		}
		if prev, ok := lastBySym[tick.Symbol]; ok {
			if ts.Before(prev) {
				return fmt.Errorf("ticks[%d]: out-of-order timestamp for %s", i, tick.Symbol)
			}
		}
		if persisted, ok := s.shards[shardFor(tick.Symbol)].lastTickTS(tick.Symbol); ok {
			pt, err := timefmt.ParseRFC3339(persisted)
			if err != nil {
				return fmt.Errorf("ticks[%d]: corrupted persisted state", i)
			}
			if ts.Before(pt) {
				return fmt.Errorf("ticks[%d]: out-of-order timestamp for %s", i, tick.Symbol)
			}
		}
		lastBySym[tick.Symbol] = ts
	}
	return nil
}

func isFinite(f float64) bool {
	return !math.IsNaN(f) && !math.IsInf(f, 0)
}
