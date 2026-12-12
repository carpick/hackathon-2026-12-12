package indicator

import (
	"math"

	"github.com/carpick/hackathon-2026-12-12/app/engine"
)

type instance interface {
	onClose(close float64)
	values(spec Spec) map[string]float64
	replay(closes []float64)
}

type smaInst struct {
	period int
	sum    float64
	buf    []float64
	ready  bool
	last   float64
}

func (s *smaInst) onClose(c float64) {
	if len(s.buf) < s.period {
		s.buf = append(s.buf, c)
		s.sum += c
		if len(s.buf) == s.period {
			s.last = s.sum / float64(s.period)
			s.ready = true
		}
		return
	}
	s.sum -= s.buf[0]
	copy(s.buf, s.buf[1:])
	s.buf[s.period-1] = c
	s.sum += c
	s.last = s.sum / float64(s.period)
	s.ready = true
}

func (s *smaInst) replay(closes []float64) {
	*s = smaInst{period: s.period}
	for _, c := range closes {
		s.onClose(c)
	}
}

func (s *smaInst) values(spec Spec) map[string]float64 {
	if !s.ready {
		return nil
	}
	return map[string]float64{spec.Key(): s.last}
}

type emaInst struct {
	period int
	k      float64
	count  int
	sum    float64
	val    float64
	ready  bool
}

func (e *emaInst) onClose(c float64) {
	e.count++
	if !e.ready {
		e.sum += c
		if e.count >= e.period {
			e.val = e.sum / float64(e.period)
			e.ready = true
		}
		return
	}
	e.val = c*e.k + e.val*(1-e.k)
}

func (e *emaInst) replay(closes []float64) {
	pe := e.period
	*e = emaInst{period: pe, k: 2 / float64(pe+1)}
	for _, c := range closes {
		e.onClose(c)
	}
}

func (e *emaInst) values(spec Spec) map[string]float64 {
	if !e.ready {
		return nil
	}
	return map[string]float64{spec.Key(): e.val}
}

type rsiInst struct {
	period  int
	prev    float64
	hasPrev bool
	count   int
	avgGain float64
	avgLoss float64
	ready   bool
	gainSum float64
	lossSum float64
	last    float64
}

func (r *rsiInst) onClose(c float64) {
	if !r.hasPrev {
		r.prev = c
		r.hasPrev = true
		return
	}
	chg := c - r.prev
	r.prev = c
	var gain, loss float64
	if chg > 0 {
		gain = chg
	}
	if chg < 0 {
		loss = -chg
	}
	r.count++
	if !r.ready {
		r.gainSum += gain
		r.lossSum += loss
		if r.count >= r.period {
			r.avgGain = r.gainSum / float64(r.period)
			r.avgLoss = r.lossSum / float64(r.period)
			r.ready = true
			r.last = rsiValue(r.avgGain, r.avgLoss)
		}
		return
	}
	r.avgGain = (r.avgGain*float64(r.period-1) + gain) / float64(r.period)
	r.avgLoss = (r.avgLoss*float64(r.period-1) + loss) / float64(r.period)
	r.last = rsiValue(r.avgGain, r.avgLoss)
}

func rsiValue(avgGain, avgLoss float64) float64 {
	if avgLoss == 0 {
		if avgGain == 0 {
			return 0
		}
		return 100
	}
	rs := avgGain / avgLoss
	return 100 - (100 / (1 + rs))
}

func (r *rsiInst) replay(closes []float64) {
	pp := r.period
	*r = rsiInst{period: pp}
	for _, c := range closes {
		r.onClose(c)
	}
}

func (r *rsiInst) values(spec Spec) map[string]float64 {
	if !r.ready {
		return nil
	}
	return map[string]float64{spec.Key(): r.last}
}

type macdInst struct {
	spec      Spec
	fast      *emaInst
	slow      *emaInst
	signal    *emaInst
	macd      float64
	macdSig   float64
	macdHist  float64
	readyMACD bool
	readySig  bool
}

func newMACD(spec Spec) *macdInst {
	f, sl, sig := engine.MACDPeriods(spec.IndicatorOperand)
	return &macdInst{
		spec:   spec,
		fast:   &emaInst{period: f, k: 2 / float64(f+1)},
		slow:   &emaInst{period: sl, k: 2 / float64(sl+1)},
		signal: &emaInst{period: sig, k: 2 / float64(sig+1)},
	}
}

func (m *macdInst) onClose(c float64) {
	m.fast.onClose(c)
	m.slow.onClose(c)
	if !m.fast.ready || !m.slow.ready {
		return
	}
	m.macd = m.fast.val - m.slow.val
	m.readyMACD = true
	m.signal.onClose(m.macd)
	if m.signal.ready {
		m.macdSig = m.signal.val
		m.macdHist = m.macd - m.macdSig
		m.readySig = true
	}
}

func (m *macdInst) replay(closes []float64) {
	ns := newMACD(m.spec)
	*m = *ns
	for _, c := range closes {
		m.onClose(c)
	}
}

func (m *macdInst) values(spec Spec) map[string]float64 {
	if !m.readyMACD {
		return nil
	}
	out := make(map[string]float64, 3)
	for _, o := range engine.MACDOutputs() {
		op := spec.IndicatorOperand
		oCopy := o
		op.Output = &oCopy
		key := engine.IndicatorContextKey(op)
		switch o {
		case "macd":
			out[key] = m.macd
		case "macd_signal":
			if !m.readySig {
				continue
			}
			out[key] = m.macdSig
		case "macd_hist":
			if !m.readySig {
				continue
			}
			out[key] = m.macdHist
		}
	}
	return out
}

type bbInst struct {
	spec   Spec
	period int
	sd     float64
	sma    smaInst
}

func newBB(spec Spec) *bbInst {
	return &bbInst{
		spec:   spec,
		period: spec.TimePeriod,
		sd:     engine.BBandsSD(spec.IndicatorOperand),
		sma:    smaInst{period: spec.TimePeriod},
	}
}

func (b *bbInst) onClose(c float64) {
	b.sma.onClose(c)
}

func (b *bbInst) replay(closes []float64) {
	nb := newBB(b.spec)
	*b = *nb
	for _, c := range closes {
		b.onClose(c)
	}
}

func (b *bbInst) values(spec Spec) map[string]float64 {
	if !b.sma.ready {
		return nil
	}
	mean := b.sma.last
	closes := b.sma.buf
	var sumSq float64
	for _, v := range closes {
		d := v - mean
		sumSq += d * d
	}
	std := math.Sqrt(sumSq / float64(len(closes)))
	upper := mean + b.sd*std
	lower := mean - b.sd*std
	out := make(map[string]float64, 3)
	for _, o := range engine.BBandsOutputs() {
		op := spec.IndicatorOperand
		oCopy := o
		op.Output = &oCopy
		key := engine.IndicatorContextKey(op)
		switch o {
		case "upper_band":
			out[key] = upper
		case "middle_band":
			out[key] = mean
		case "lower_band":
			out[key] = lower
		}
	}
	return out
}

type rocInst struct {
	period int
	buf    []float64
	last   float64
	ready  bool
}

func (r *rocInst) onClose(c float64) {
	r.buf = append(r.buf, c)
	if len(r.buf) > r.period+1 {
		r.buf = r.buf[1:]
	}
	if len(r.buf) <= r.period {
		return
	}
	base := r.buf[0]
	if base == 0 {
		return
	}
	r.last = ((c - base) / base) * 100
	r.ready = true
}

func (r *rocInst) replay(closes []float64) {
	pp := r.period
	*r = rocInst{period: pp}
	for _, c := range closes {
		r.onClose(c)
	}
}

func (r *rocInst) values(spec Spec) map[string]float64 {
	if !r.ready {
		return nil
	}
	return map[string]float64{spec.Key(): r.last}
}

// SymbolEngine holds deduplicated indicator instances for one symbol.
type SymbolEngine struct {
	byKey map[string]instance
	specs []Spec
}

func NewSymbolEngine(specs []Spec) *SymbolEngine {
	se := &SymbolEngine{byKey: make(map[string]instance), specs: specs}
	for _, sp := range specs {
		se.ensure(sp)
	}
	return se
}

func (se *SymbolEngine) ensure(sp Spec) instance {
	ik := sp.InstanceKey()
	if inst, ok := se.byKey[ik]; ok {
		return inst
	}
	var inst instance
	switch sp.Name {
	case "sma":
		inst = &smaInst{period: sp.TimePeriod}
	case "ema":
		inst = &emaInst{period: sp.TimePeriod, k: 2 / float64(sp.TimePeriod+1)}
	case "rsi":
		inst = &rsiInst{period: sp.TimePeriod}
	case "macd":
		inst = newMACD(sp)
	case "bbands":
		inst = newBB(sp)
	case "roc":
		inst = &rocInst{period: sp.TimePeriod}
	default:
		return nil
	}
	se.byKey[ik] = inst
	return inst
}

func (se *SymbolEngine) Register(sp Spec) {
	if _, ok := se.byKey[sp.InstanceKey()]; ok {
		return
	}
	se.specs = append(se.specs, sp)
	se.ensure(sp)
}

func (se *SymbolEngine) Replay(interval string, closes []float64) {
	for _, sp := range se.specs {
		if sp.Interval != interval {
			continue
		}
		if inst := se.ensure(sp); inst != nil {
			inst.replay(closes)
		}
	}
}

// OnClose updates instances for the interval and returns context keys for the latest bar.
func (se *SymbolEngine) OnClose(interval string, close float64) map[string]float64 {
	out := make(map[string]float64)
	for _, sp := range se.specs {
		if sp.Interval != interval {
			continue
		}
		inst := se.ensure(sp)
		if inst == nil {
			continue
		}
		inst.onClose(close)
		for k, v := range inst.values(sp) {
			out[k] = v
		}
	}
	return out
}

// CurValues reads current values without mutating.
func (se *SymbolEngine) CurValues() map[string]float64 {
	out := make(map[string]float64)
	for _, sp := range se.specs {
		inst := se.ensure(sp)
		if inst == nil {
			continue
		}
		for k, v := range inst.values(sp) {
			out[k] = v
		}
	}
	return out
}

// ReplayFromCandles rebuilds prev/cur indicator maps from close rings only.
func ReplayFromCandles(specs []Spec, intervals map[string]*IntervalCandles) (prev, cur map[string]float64) {
	prev = make(map[string]float64)
	cur = make(map[string]float64)
	for _, iv := range StreamIntervals {
		c := intervals[iv]
		if c == nil || c.Closes.Len() == 0 {
			continue
		}
		closes := c.Closes.Closes()
		ivSpecs := filterSpecs(specs, iv)
		if len(ivSpecs) == 0 {
			continue
		}
		se := NewSymbolEngine(ivSpecs)
		var last map[string]float64
		for _, cl := range closes {
			if last != nil {
				prev = mergeMaps(prev, last)
			}
			last = se.OnClose(iv, cl)
		}
		cur = mergeMaps(cur, last)
	}
	return prev, cur
}

func filterSpecs(specs []Spec, interval string) []Spec {
	var out []Spec
	for _, s := range specs {
		if s.Interval == interval {
			out = append(out, s)
		}
	}
	return out
}

func mergeMaps(dst, src map[string]float64) map[string]float64 {
	if dst == nil {
		dst = make(map[string]float64, len(src))
	}
	for k, v := range src {
		dst[k] = v
	}
	return dst
}
