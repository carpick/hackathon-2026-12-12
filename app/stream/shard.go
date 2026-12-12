package stream

import (
	"encoding/json"
	"hash/fnv"
	"strings"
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
	hasState      bool
	lastTickTS    string
	lastPrice     float64
	candles       map[string]*indicator.IntervalCandles
	indEngine     *indicator.SymbolEngine
	indPrev       map[string]float64
	indCur        map[string]float64
	specSignature string
	intervalWarm  map[string]bool
	candlesDirty  bool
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

type shardSnapshot struct {
	covered     map[string]struct{}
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
	tick                 Tick
	index                *RuleIndex
	now                  time.Time
	allowCloseCorrection bool
	resp                 chan tickResult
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
		res := s.process(job.tick, job.index, job.now, job.allowCloseCorrection)
		job.resp <- res
	}
	close(s.done)
}

func (s *shard) close() {
	close(s.jobs)
	<-s.done
}

func (s *shard) processSync(tick Tick, idx *RuleIndex, now time.Time, allowCloseCorrection bool) tickResult {
	resp := make(chan tickResult, 1)
	s.jobs <- shardJob{tick: tick, index: idx, now: now, allowCloseCorrection: allowCloseCorrection, resp: resp}
	return <-resp
}

func cloneSymbolMem(mem *symbolMem) symbolMem {
	if mem == nil {
		return symbolMem{}
	}
	out := symbolMem{
		hasState:      mem.hasState,
		lastTickTS:    mem.lastTickTS,
		lastPrice:     mem.lastPrice,
		specSignature: mem.specSignature,
		candlesDirty:  mem.candlesDirty,
		indPrev:       cloneMap(mem.indPrev),
		indCur:        cloneMap(mem.indCur),
		candles:       indicator.CloneIntervals(mem.candles),
	}
	if mem.intervalWarm != nil {
		out.intervalWarm = make(map[string]bool, len(mem.intervalWarm))
		for k, v := range mem.intervalWarm {
			out.intervalWarm[k] = v
		}
	}
	return out
}

// snapshot captures the state of the given symbols only (memory + per-rule matched),
// so a rollback leaves every other symbol in the shard untouched.
func (s *shard) snapshot(symbols map[string]struct{}) shardSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap := shardSnapshot{
		covered:     make(map[string]struct{}, len(symbols)),
		symbols:     make(map[string]symbolMem, len(symbols)),
		ruleMatched: make(map[ruleKey]bool),
	}
	for sym := range symbols {
		snap.covered[sym] = struct{}{}
		if mem := s.symbols[sym]; mem != nil {
			snap.symbols[sym] = cloneSymbolMem(mem)
		}
	}
	for k, v := range s.ruleMatched {
		if _, ok := symbols[k.symbol]; ok {
			snap.ruleMatched[k] = v
		}
	}
	return snap
}

func (s *shard) restore(snap shardSnapshot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for sym := range snap.covered {
		if mem, ok := snap.symbols[sym]; ok {
			m := mem
			m.indEngine = nil
			s.symbols[sym] = &m
		} else {
			delete(s.symbols, sym)
		}
	}
	for k := range s.ruleMatched {
		if _, ok := snap.covered[k.symbol]; ok {
			delete(s.ruleMatched, k)
		}
	}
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

func (s *shard) loadSymbol(sym string, lastTS string, snap json.RawMessage, specs []indicator.Spec) error {
	price, intervals, indPrev, indCur, err := indicator.DecodeSnapshot(snap)
	if err != nil {
		return err
	}
	sp := toSpecs(specs)
	sig := indicator.SpecSignature(sp)
	mem := &symbolMem{
		hasState:      lastTS != "" || price != 0,
		lastTickTS:    lastTS,
		lastPrice:     price,
		indPrev:       cloneMap(indPrev),
		indCur:        cloneMap(indCur),
		specSignature: sig,
		intervalWarm:  make(map[string]bool),
	}
	if len(sp) > 0 {
		mem.candles = intervals
		if mem.candles == nil {
			mem.candles = make(map[string]*indicator.IntervalCandles)
		}
		for _, iv := range indicator.StreamIntervals {
			if mem.candles[iv] == nil {
				mem.candles[iv] = &indicator.IntervalCandles{Interval: iv}
			}
			// Live symbols are re-warmed after a restart: bars are merged by bucket
			// start, which backfills the downtime gap without duplicating bars.
			// EVAL: symbols never warm up, so their persisted bars stay authoritative.
			if mem.candles[iv].Closes.Len() > 0 && strings.HasPrefix(sym, "EVAL:") {
				mem.intervalWarm[iv] = true
			}
		}
		mem.indEngine = indicator.NewSymbolEngine(sp)
		for _, iv := range indicator.StreamIntervals {
			if c := mem.candles[iv]; c != nil {
				mem.indEngine.Replay(iv, c.Closes.Closes())
			}
		}
		if len(mem.indCur) == 0 && len(mem.indPrev) == 0 {
			mem.indPrev, mem.indCur = indicator.SimulateLiveBarCloses(sp, mem.candles)
		}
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

func (s *shard) symbolNeedsWarmup(symbol string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	mem := s.symbols[symbol]
	if mem == nil || mem.candles == nil {
		return true
	}
	for _, iv := range indicator.StreamIntervals {
		if !mem.intervalWarm[iv] {
			return true
		}
	}
	return false
}

func (s *shard) process(tick Tick, idx *RuleIndex, now time.Time, allowCloseCorrection bool) tickResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.evaluateAndApplyLocked(tick, idx, now, allowCloseCorrection)
}

func (s *shard) evaluateAndApplyLocked(tick Tick, idx *RuleIndex, now time.Time, allowCloseCorrection bool) tickResult {
	_, needsIntra := idx.NeedsIntraday[tick.Symbol]

	mem := s.symbols[tick.Symbol]
	if mem == nil {
		mem = &symbolMem{
			indPrev:      make(map[string]float64),
			indCur:       make(map[string]float64),
			intervalWarm: make(map[string]bool),
		}
		s.symbols[tick.Symbol] = mem
	}

	if mem.hasState && mem.lastTickTS != "" {
		if prevTS, err := timefmt.ParseRFC3339(mem.lastTickTS); err == nil {
			if tick.Timestamp.UTC().Before(prevTS) {
				if allowCloseCorrection && needsIntra {
					return s.applyClosedBarCorrectionLocked(mem, tick, idx.IndicatorSpecs[tick.Symbol], now)
				}
				return tickResult{}
			}
		}
	}

	specs := idx.IndicatorSpecs[tick.Symbol]
	if needsIntra {
		s.ensureCandles(mem)
		s.syncIndicatorEngine(mem, specs)
	}

	var prevInd map[string]float64
	if needsIntra {
		prevInd = cloneMap(mem.indCur)
	}

	var pending []struct {
		iv    string
		close float64
	}
	anyBarClose := false
	if needsIntra {
		for _, iv := range indicator.StreamIntervals {
			c := mem.candles[iv]
			closed, didClose, accepted := c.OnTick(tick.Price, tick.Timestamp)
			if !accepted {
				return tickResult{}
			}
			if didClose {
				pending = append(pending, struct {
					iv    string
					close float64
				}{iv, closed})
				anyBarClose = true
			}
		}
		mem.indPrev = prevInd
		if anyBarClose {
			for _, p := range pending {
				merged := mem.indEngine.OnClose(p.iv, p.close)
				for k, v := range merged {
					mem.indCur[k] = v
				}
			}
			mem.candlesDirty = true
		}
	}

	var prev engine.EvalContext
	if mem.hasState {
		if needsIntra {
			prev = buildEvalContext(mem.lastPrice, mem.indPrev)
		} else {
			prev = engine.EvalContext{"price": mem.lastPrice}
		}
	}

	var cur engine.EvalContext
	if needsIntra {
		cur = buildEvalContext(tick.Price, mem.indCur)
	} else {
		cur = engine.EvalContext{"price": tick.Price}
	}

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

	includeIntervals := needsIntra
	snap, _ := indicator.EncodeSnapshot(tick.Price, mem.candles, mem.indPrev, mem.indCur, includeIntervals)
	su := &streamrepo.SymbolState{
		Symbol:     tick.Symbol,
		LastTickTS: triggeredAt,
		Snapshot:   snap,
		UpdatedAt:  nowStr,
	}
	return tickResult{symbolUpdate: su, ruleUpdates: ruleUpdates, alerts: alerts}
}

func (s *shard) applyClosedBarCorrectionLocked(mem *symbolMem, tick Tick, specs []indicator.Spec, now time.Time) tickResult {
	s.ensureCandles(mem)
	s.syncIndicatorEngine(mem, specs)
	corrected := false
	for _, iv := range indicator.StreamIntervals {
		if c := mem.candles[iv]; c != nil && c.CorrectClosedBar(tick.Price, tick.Timestamp) {
			corrected = true
		}
	}
	if !corrected {
		return tickResult{}
	}
	mem.candlesDirty = true
	sp := toSpecs(specs)
	mem.indEngine = indicator.NewSymbolEngine(sp)
	for _, iv := range indicator.StreamIntervals {
		if c := mem.candles[iv]; c != nil {
			mem.indEngine.Replay(iv, c.Closes.Closes())
		}
	}
	mem.indCur = cloneMap(mem.indEngine.CurValues())
	mem.indPrev = cloneMap(mem.indCur)
	nowStr := timefmt.FormatUTC(now.UTC())
	snap, _ := indicator.EncodeSnapshot(mem.lastPrice, mem.candles, mem.indPrev, mem.indCur, true)
	return tickResult{
		symbolUpdate: &streamrepo.SymbolState{
			Symbol:     tick.Symbol,
			LastTickTS: mem.lastTickTS,
			Snapshot:   snap,
			UpdatedAt:  nowStr,
		},
	}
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
	sig := indicator.SpecSignature(sp)
	if sig == mem.specSignature && mem.indEngine != nil {
		return
	}
	mem.indEngine = indicator.NewSymbolEngine(sp)
	for _, iv := range indicator.StreamIntervals {
		if c := mem.candles[iv]; c != nil {
			mem.indEngine.Replay(iv, c.Closes.Closes())
		}
	}
	if len(mem.indCur) == 0 {
		mem.indPrev, mem.indCur = indicator.SimulateLiveBarCloses(sp, mem.candles)
	}
	mem.specSignature = sig
}

func (s *shard) applyWarmup(symbol string, interval string, historical []indicator.Bar, specs []indicator.Spec) bool {
	if len(historical) == 0 {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	mem := s.symbols[symbol]
	if mem == nil {
		mem = &symbolMem{
			indPrev:      make(map[string]float64),
			indCur:       make(map[string]float64),
			intervalWarm: make(map[string]bool),
		}
		s.symbols[symbol] = mem
	}
	s.ensureCandles(mem)
	if mem.intervalWarm[interval] && mem.candles[interval].Closes.Len() > 0 {
		return false
	}
	c := mem.candles[interval]
	var openStart time.Time
	if c.Open != nil {
		openStart = c.Open.BucketStart
	}
	merged := indicator.MergeHistoricalBars(c.Closes.Bars(), historical, openStart)
	indicator.ReplaceBars(c, merged)
	mem.intervalWarm[interval] = true
	mem.candlesDirty = true

	sp := toSpecs(specs)
	sig := indicator.SpecSignature(sp)
	mem.indEngine = indicator.NewSymbolEngine(sp)
	for _, iv := range indicator.StreamIntervals {
		if ic := mem.candles[iv]; ic != nil {
			mem.indEngine.Replay(iv, ic.Closes.Closes())
		}
	}
	mem.indPrev, mem.indCur = indicator.SimulateLiveBarCloses(sp, mem.candles)
	mem.specSignature = sig
	return true
}

func (s *shard) intervalCloseCount(symbol, interval string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	mem := s.symbols[symbol]
	if mem == nil || mem.candles == nil {
		return 0
	}
	c := mem.candles[interval]
	if c == nil {
		return 0
	}
	return c.Closes.Len()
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
