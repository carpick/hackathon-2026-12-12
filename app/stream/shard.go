package stream

import (
	"encoding/json"
	"hash/fnv"
	"sync"
	"time"

	alertrepo "github.com/carpick/hackathon-2026-12-12/app/alert/repository"
	"github.com/carpick/hackathon-2026-12-12/app/engine"
	streamrepo "github.com/carpick/hackathon-2026-12-12/app/stream/repository"
	"github.com/carpick/hackathon-2026-12-12/internal/ids"
	"github.com/carpick/hackathon-2026-12-12/internal/timefmt"
)

func shardFor(symbol string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(symbol))
	return int(h.Sum32() % shardCount)
}

type symbolMem struct {
	hasState   bool
	lastTickTS string
	prevSnap   engine.EvalContext
}

type ruleKey struct {
	ruleID string
	symbol string
}

type tickResult struct {
	symbol       string
	symbolUpdate *streamrepo.SymbolState
	ruleUpdates  []streamrepo.RuleState
	alerts       []alertrepo.Alert
}

type shardSnapshot struct {
	symbols     map[string]symbolMem
	ruleMatched map[ruleKey]bool
}

type shard struct {
	mu          sync.Mutex
	symbols     map[string]*symbolMem
	ruleMatched map[ruleKey]bool

	jobs chan shardJob
	done chan struct{}
}

type shardJob struct {
	tick  Tick
	index *RuleIndex
	now   time.Time
	resp  chan tickResult
}

func newShard() *shard {
	s := &shard{
		symbols:     make(map[string]*symbolMem),
		ruleMatched: make(map[ruleKey]bool),
		jobs:        make(chan shardJob, 64),
		done:        make(chan struct{}),
	}
	go s.loop()
	return s
}

func (s *shard) loop() {
	for job := range s.jobs {
		res := s.process(job.tick, job.index, job.now)
		job.resp <- res
	}
	close(s.done)
}

func (s *shard) close() {
	close(s.jobs)
	<-s.done
}

func (s *shard) processSync(tick Tick, idx *RuleIndex, now time.Time) tickResult {
	resp := make(chan tickResult, 1)
	s.jobs <- shardJob{tick: tick, index: idx, now: now, resp: resp}
	return <-resp
}

func (s *shard) snapshot() shardSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap := shardSnapshot{
		symbols:     make(map[string]symbolMem, len(s.symbols)),
		ruleMatched: make(map[ruleKey]bool, len(s.ruleMatched)),
	}
	for sym, mem := range s.symbols {
		if mem != nil {
			prev := engine.EvalContext{}
			for k, v := range mem.prevSnap {
				prev[k] = v
			}
			snap.symbols[sym] = symbolMem{
				hasState: mem.hasState, lastTickTS: mem.lastTickTS, prevSnap: prev,
			}
		}
	}
	for k, v := range s.ruleMatched {
		snap.ruleMatched[k] = v
	}
	return snap
}

func (s *shard) restore(snap shardSnapshot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.symbols = make(map[string]*symbolMem, len(snap.symbols))
	for sym, mem := range snap.symbols {
		prev := engine.EvalContext{}
		for k, v := range mem.prevSnap {
			prev[k] = v
		}
		s.symbols[sym] = &symbolMem{
			hasState: mem.hasState, lastTickTS: mem.lastTickTS, prevSnap: prev,
		}
	}
	s.ruleMatched = make(map[ruleKey]bool, len(snap.ruleMatched))
	for k, v := range snap.ruleMatched {
		s.ruleMatched[k] = v
	}
}

func (s *shard) removeRule(ruleID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k := range s.ruleMatched {
		if k.ruleID == ruleID {
			delete(s.ruleMatched, k)
		}
	}
}

func (s *shard) loadSymbol(sym string, lastTS string, snap engine.EvalContext) {
	s.mu.Lock()
	defer s.mu.Unlock()
	has := lastTS != "" || len(snap) > 0
	s.symbols[sym] = &symbolMem{hasState: has, lastTickTS: lastTS, prevSnap: snap}
}

func (s *shard) loadMatched(ruleID, symbol string, matched bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ruleMatched[ruleKey{ruleID, symbol}] = matched
}

func (s *shard) lastTickTS(symbol string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	mem, ok := s.symbols[symbol]
	if !ok || !mem.hasState {
		return "", false
	}
	return mem.lastTickTS, true
}

func (s *shard) process(tick Tick, idx *RuleIndex, now time.Time) tickResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.evaluateAndApplyLocked(tick, idx, now)
}

func (s *shard) evaluateAndApplyLocked(tick Tick, idx *RuleIndex, now time.Time) tickResult {
	mem := s.symbols[tick.Symbol]
	if mem == nil {
		mem = &symbolMem{}
		s.symbols[tick.Symbol] = mem
	}

	var prev engine.EvalContext
	if mem.hasState {
		prev = mem.prevSnap
	}
	cur := engine.EvalContext{"price": tick.Price}

	triggeredAt := timefmt.FormatUTC(tick.Timestamp)
	detected := now.UTC()
	if detected.Before(tick.Timestamp.UTC()) {
		detected = tick.Timestamp.UTC()
	}
	detectedAt := timefmt.FormatUTC(detected)

	var alerts []alertrepo.Alert
	var ruleUpdates []streamrepo.RuleState
	nowStr := timefmt.FormatUTC(now.UTC())

	rules := idx.BySymbol[tick.Symbol]
	for _, rule := range rules {
		matchedNow := engine.Eval(rule.Condition, prev, cur)
		key := ruleKey{rule.RuleID, tick.Symbol}
		was := s.ruleMatched[key]
		if matchedNow && !was {
			alerts = append(alerts, alertrepo.Alert{
				AlertID:     ids.AlertID(rule.RuleID, tick.Symbol, triggeredAt),
				RuleID:      rule.RuleID,
				UserID:      rule.UserID,
				Symbol:      tick.Symbol,
				TriggeredAt: triggeredAt,
				DetectedAt:  detectedAt,
				Values:      valuesJSON(tick.Price),
			})
			s.ruleMatched[key] = true
			ruleUpdates = append(ruleUpdates, streamrepo.RuleState{
				RuleID: rule.RuleID, Symbol: tick.Symbol, Matched: true, UpdatedAt: nowStr,
			})
		} else if !matchedNow && was {
			s.ruleMatched[key] = false
			ruleUpdates = append(ruleUpdates, streamrepo.RuleState{
				RuleID: rule.RuleID, Symbol: tick.Symbol, Matched: false, UpdatedAt: nowStr,
			})
		}
	}

	mem.prevSnap = cur
	mem.hasState = true
	mem.lastTickTS = triggeredAt

	su := &streamrepo.SymbolState{
		Symbol:     tick.Symbol,
		LastTickTS: triggeredAt,
		Snapshot:   snapshotJSON(cur),
		UpdatedAt:  nowStr,
	}
	return tickResult{symbol: tick.Symbol, symbolUpdate: su, ruleUpdates: ruleUpdates, alerts: alerts}
}

func snapshotJSON(ctx engine.EvalContext) json.RawMessage {
	b, _ := json.Marshal(ctx)
	return b
}
