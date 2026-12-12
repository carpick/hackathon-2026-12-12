package stream

import (
	"encoding/json"
	"hash/fnv"
	"sync"
	"time"

	alertrepo "github.com/carpick/hackathon-2026-12-12/app/alert/repository"
	"github.com/carpick/hackathon-2026-12-12/app/engine"
	"github.com/carpick/hackathon-2026-12-12/app/indicator"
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
	lastPrice  float64
	candles    map[string]*indicator.IntervalCandles
	indEngine  *indicator.SymbolEngine
	indPrev    map[string]float64
	indCur     map[string]float64
	specCount  int
}

type ruleKey struct {
	ruleID string
	symbol string
}

type tickResult struct {
	symbolUpdate *streamrepo.SymbolState
	ruleUpdates  []streamrepo.RuleState
	alerts       []alertrepo.Alert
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

func (s *shard) loadSymbol(sym string, lastTS string, snap json.RawMessage, specs []indicator.Spec) error {
	price, intervals, err := indicator.DecodeSnapshot(snap)
	if err != nil {
		return err
	}
	if intervals == nil {
		intervals = make(map[string]*indicator.IntervalCandles)
	}
	for _, iv := range indicator.StreamIntervals {
		if intervals[iv] == nil {
			intervals[iv] = &indicator.IntervalCandles{Interval: iv}
		}
	}
	indPrev, indCur := indicator.ReplayFromCandles(toSpecs(specs), intervals)
	sp := toSpecs(specs)
	mem := &symbolMem{
		hasState:   lastTS != "" || price != 0 || len(indCur) > 0,
		lastTickTS: lastTS,
		lastPrice:  price,
		candles:    intervals,
		indEngine:  indicator.NewSymbolEngine(sp),
		indPrev:    indPrev,
		indCur:     indCur,
		specCount:  len(sp),
	}
	s.mu.Lock()
	s.symbols[sym] = mem
	s.mu.Unlock()
	return nil
}

func toSpecs(specs []indicator.Spec) []indicator.Spec {
	if len(specs) == 0 {
		return nil
	}
	out := make([]indicator.Spec, len(specs))
	copy(out, specs)
	return out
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

	mem := s.symbols[tick.Symbol]
	if mem == nil {
		mem = &symbolMem{
			candles:   make(map[string]*indicator.IntervalCandles),
			indPrev:   make(map[string]float64),
			indCur:    make(map[string]float64),
			indEngine: indicator.NewSymbolEngine(nil),
		}
		s.symbols[tick.Symbol] = mem
	}
	specs := idx.IndicatorSpecs[tick.Symbol]
	s.ensureCandles(mem)
	s.syncIndicatorEngine(mem, specs)

	prev := buildEvalContext(mem.lastPrice, mem.indPrev)
	if !mem.hasState {
		prev = nil
	}

	for _, iv := range indicator.StreamIntervals {
		c := mem.candles[iv]
		closed, didClose := c.OnTick(tick.Price, tick.Timestamp)
		if didClose {
			mem.indPrev = cloneMap(mem.indCur)
			merged := mem.indEngine.OnClose(iv, closed)
			for k, v := range merged {
				mem.indCur[k] = v
			}
		}
	}

	cur := buildEvalContext(tick.Price, mem.indCur)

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
				Values:      valuesJSON(tick.Price, cur),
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

	mem.lastPrice = tick.Price
	mem.hasState = true
	mem.lastTickTS = triggeredAt

	snap, _ := indicator.EncodeSnapshot(tick.Price, mem.candles)
	su := &streamrepo.SymbolState{
		Symbol:     tick.Symbol,
		LastTickTS: triggeredAt,
		Snapshot:   snap,
		UpdatedAt:  nowStr,
	}
	return tickResult{symbolUpdate: su, ruleUpdates: ruleUpdates, alerts: alerts}
}

func (s *shard) ensureCandles(mem *symbolMem) {
	if mem.candles == nil {
		mem.candles = make(map[string]*indicator.IntervalCandles)
	}
	for _, iv := range indicator.StreamIntervals {
		if mem.candles[iv] == nil {
			mem.candles[iv] = &indicator.IntervalCandles{Interval: iv}
		}
	}
}

func (s *shard) syncIndicatorEngine(mem *symbolMem, specs []indicator.Spec) {
	sp := toSpecs(specs)
	if len(sp) != mem.specCount {
		mem.indEngine = indicator.NewSymbolEngine(sp)
		for _, iv := range indicator.StreamIntervals {
			mem.indEngine.Replay(iv, mem.candles[iv].Closes.Closes())
		}
		mem.indPrev, mem.indCur = indicator.ReplayFromCandles(sp, mem.candles)
		mem.specCount = len(sp)
	}
}

func (s *shard) applyWarmup(symbol string, interval string, closes []float64, specs []indicator.Spec) {
	s.mu.Lock()
	defer s.mu.Unlock()
	mem := s.symbols[symbol]
	if mem == nil {
		mem = &symbolMem{
			candles:   make(map[string]*indicator.IntervalCandles),
			indPrev:   make(map[string]float64),
			indCur:    make(map[string]float64),
			indEngine: indicator.NewSymbolEngine(nil),
		}
		s.symbols[symbol] = mem
	}
	s.ensureCandles(mem)
	c := mem.candles[interval]
	if c == nil {
		return
	}
	for _, cl := range closes {
		c.Closes.Append(cl)
	}
	sp := toSpecs(specs)
	mem.indEngine = indicator.NewSymbolEngine(sp)
	for _, iv := range indicator.StreamIntervals {
		mem.indEngine.Replay(iv, mem.candles[iv].Closes.Closes())
	}
	mem.indPrev, mem.indCur = indicator.ReplayFromCandles(sp, mem.candles)
	mem.specCount = len(sp)
}

func buildEvalContext(price float64, ind map[string]float64) engine.EvalContext {
	ctx := engine.EvalContext{"price": price}
	for k, v := range ind {
		ctx[k] = v
	}
	return ctx
}

func cloneMap(m map[string]float64) map[string]float64 {
	if m == nil {
		return make(map[string]float64)
	}
	out := make(map[string]float64, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func valuesJSON(price float64, ctx engine.EvalContext) json.RawMessage {
	out := make(map[string]float64, len(ctx)+1)
	for k, v := range ctx {
		out[k] = v
	}
	out["price"] = price
	b, _ := json.Marshal(out)
	return json.RawMessage(b)
}
