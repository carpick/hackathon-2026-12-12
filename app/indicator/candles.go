package indicator

import (
	"encoding/json"
	"sort"
	"time"

	"github.com/carpick/hackathon-2026-12-12/internal/timefmt"
)

const CloseRingCapacity = 1000

// OpenBucket is the in-progress candle (close-only).
type OpenBucket struct {
	BucketStart time.Time
	Close       float64
	LastTickTS  time.Time
}

// Bar is one closed candle: its bucket start and close price.
// A zero Start means the bar time is unknown (legacy snapshots).
type Bar struct {
	Start time.Time
	Close float64
}

// CloseRing stores closed bar closes in chronological order with bounded capacity.
// starts[i] is the bucket start of data[i] (zero when unknown).
type CloseRing struct {
	data   []float64
	starts []time.Time
}

func (r *CloseRing) Len() int { return len(r.data) }

// Append adds a close with an unknown bucket start.
func (r *CloseRing) Append(close float64) {
	r.AppendAt(time.Time{}, close)
}

// AppendAt adds a close for the bar starting at start.
func (r *CloseRing) AppendAt(start time.Time, close float64) {
	if len(r.starts) != len(r.data) {
		r.starts = make([]time.Time, len(r.data))
	}
	if len(r.data) < CloseRingCapacity {
		r.data = append(r.data, close)
		r.starts = append(r.starts, start.UTC())
		return
	}
	copy(r.data, r.data[1:])
	copy(r.starts, r.starts[1:])
	r.data[CloseRingCapacity-1] = close
	r.starts[CloseRingCapacity-1] = start.UTC()
}

// Bars returns closed bars oldest-first.
func (r *CloseRing) Bars() []Bar {
	if len(r.data) == 0 {
		return nil
	}
	out := make([]Bar, len(r.data))
	for i, cl := range r.data {
		out[i].Close = cl
		if i < len(r.starts) {
			out[i].Start = r.starts[i]
		}
	}
	return out
}

// Closes returns closed closes oldest-first.
func (r *CloseRing) Closes() []float64 {
	if len(r.data) == 0 {
		return nil
	}
	out := make([]float64, len(r.data))
	copy(out, r.data)
	return out
}

// IntervalCandles maintains the close ring and open bucket for one interval.
type IntervalCandles struct {
	Interval string
	Closes   CloseRing
	Open     *OpenBucket
}

// OnTick updates the open candle. Out-of-order ticks (bucket before open bucket) are ignored.
func (c *IntervalCandles) OnTick(price float64, ts time.Time) (closed float64, didClose bool, accepted bool) {
	bucket := BucketStart(ts, c.Interval)
	if c.Open != nil && bucket.Before(c.Open.BucketStart) {
		return 0, false, false
	}
	accepted = true
	if c.Open == nil || !c.Open.BucketStart.Equal(bucket) {
		if c.Open != nil {
			closed = c.Open.Close
			c.Closes.AppendAt(c.Open.BucketStart, closed)
			didClose = true
		}
		c.Open = &OpenBucket{
			BucketStart: bucket,
			Close:       price,
			LastTickTS:  ts.UTC(),
		}
		return closed, didClose, accepted
	}
	c.Open.Close = price
	c.Open.LastTickTS = ts.UTC()
	return 0, false, accepted
}

// CorrectClosedBar updates the close of an already-closed bar when a live tick
// arrives with a timestamp in that bucket (correction after the bar closed).
func (c *IntervalCandles) CorrectClosedBar(price float64, ts time.Time) bool {
	if c == nil {
		return false
	}
	bucket := BucketStart(ts, c.Interval).UTC()
	if c.Open != nil && !bucket.Before(c.Open.BucketStart) {
		return false
	}
	return c.Closes.correctAt(bucket, price)
}

func (r *CloseRing) correctAt(start time.Time, close float64) bool {
	start = start.UTC()
	for i := range r.data {
		if i < len(r.starts) && r.starts[i].Equal(start) {
			r.data[i] = close
			return true
		}
	}
	return false
}

// CloneIntervalCandles deep-copies candle state.
func CloneIntervalCandles(c *IntervalCandles) *IntervalCandles {
	if c == nil {
		return nil
	}
	out := &IntervalCandles{Interval: c.Interval}
	out.Closes.data = append([]float64(nil), c.Closes.data...)
	out.Closes.starts = append([]time.Time(nil), c.Closes.starts...)
	if c.Open != nil {
		cp := *c.Open
		out.Open = &cp
	}
	return out
}

// CloneIntervals deep-copies an interval map.
func CloneIntervals(in map[string]*IntervalCandles) map[string]*IntervalCandles {
	if in == nil {
		return nil
	}
	out := make(map[string]*IntervalCandles, len(in))
	for k, v := range in {
		out[k] = CloneIntervalCandles(v)
	}
	return out
}

// ReplaceBars replaces the ring with bars (oldest-first).
func ReplaceBars(c *IntervalCandles, bars []Bar) {
	if c == nil {
		return
	}
	c.Closes = CloseRing{}
	for _, b := range bars {
		c.Closes.AppendAt(b.Start, b.Close)
	}
}

// MergeHistoricalBars unions locally built bars with historical bars by bucket start.
//
//   - Historical bars win on the same bucket: the first local bar after startup is
//     usually partial (the process started mid-bar).
//   - Historical bars at or after openStart are dropped: that bucket is still open locally.
//   - Local bars without a known start (legacy snapshots) cannot be aligned and are
//     dropped when timestamped history is available.
//
// The union fills gaps (e.g. downtime between restarts) without duplicating bars.
func MergeHistoricalBars(existing, historical []Bar, openStart time.Time) []Bar {
	byStart := make(map[int64]Bar, len(existing)+len(historical))
	haveHist := false
	for _, b := range historical {
		if b.Start.IsZero() {
			continue
		}
		if !openStart.IsZero() && !b.Start.Before(openStart) {
			continue
		}
		haveHist = true
		byStart[b.Start.UnixNano()] = Bar{Start: b.Start.UTC(), Close: b.Close}
	}
	if !haveHist {
		return existing
	}
	for _, b := range existing {
		if b.Start.IsZero() {
			continue
		}
		k := b.Start.UnixNano()
		if _, ok := byStart[k]; ok {
			continue
		}
		byStart[k] = b
	}
	out := make([]Bar, 0, len(byStart))
	for _, b := range byStart {
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start.Before(out[j].Start) })
	if len(out) > CloseRingCapacity {
		out = out[len(out)-CloseRingCapacity:]
	}
	return out
}

type intervalJSON struct {
	Closes []float64 `json:"closes"`
	Starts []string  `json:"starts,omitempty"`
	Open   *openJSON `json:"open,omitempty"`
}

type openJSON struct {
	BucketStart string  `json:"bucket_start"`
	Close       float64 `json:"close"`
	LastTickTS  string  `json:"last_tick_ts"`
}

func MarshalIntervals(intervals map[string]*IntervalCandles) map[string]intervalJSON {
	if len(intervals) == 0 {
		return nil
	}
	out := make(map[string]intervalJSON, len(intervals))
	for iv, c := range intervals {
		if c == nil || (c.Closes.Len() == 0 && c.Open == nil) {
			continue
		}
		ij := intervalJSON{Closes: c.Closes.Closes()}
		if bars := c.Closes.Bars(); len(bars) > 0 {
			known := false
			starts := make([]string, len(bars))
			for i, b := range bars {
				if !b.Start.IsZero() {
					known = true
					starts[i] = timefmt.FormatUTC(b.Start)
				}
			}
			if known {
				ij.Starts = starts
			}
		}
		if c.Open != nil {
			ij.Open = &openJSON{
				BucketStart: timefmt.FormatUTC(c.Open.BucketStart),
				Close:       c.Open.Close,
				LastTickTS:  timefmt.FormatUTC(c.Open.LastTickTS),
			}
		}
		out[iv] = ij
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func EncodeSnapshot(price float64, intervals map[string]*IntervalCandles, indPrev, indCur map[string]float64, includeIntervals bool) ([]byte, error) {
	var ivJSON map[string]intervalJSON
	if includeIntervals {
		ivJSON = MarshalIntervals(intervals)
	}
	if ivJSON == nil && len(indPrev) == 0 && len(indCur) == 0 && price == 0 {
		return json.Marshal(map[string]float64{"price": price})
	}
	wrapper := struct {
		V         int                     `json:"v"`
		Price     float64                 `json:"price"`
		Intervals map[string]intervalJSON `json:"intervals,omitempty"`
		IndPrev   map[string]float64      `json:"ind_prev,omitempty"`
		IndCur    map[string]float64      `json:"ind_cur,omitempty"`
	}{
		V:     2,
		Price: price,
	}
	if ivJSON != nil {
		wrapper.Intervals = ivJSON
	}
	if len(indPrev) > 0 {
		wrapper.IndPrev = indPrev
	}
	if len(indCur) > 0 {
		wrapper.IndCur = indCur
	}
	return json.Marshal(wrapper)
}

func isV2Snapshot(probe map[string]json.RawMessage) bool {
	if len(probe) == 0 {
		return false
	}
	_, hasV := probe["v"]
	_, hasIntervals := probe["intervals"]
	_, hasIndPrev := probe["ind_prev"]
	_, hasIndCur := probe["ind_cur"]
	return hasV || hasIntervals || hasIndPrev || hasIndCur
}

func DecodeSnapshot(raw []byte) (price float64, intervals map[string]*IntervalCandles, indPrev, indCur map[string]float64, err error) {
	if len(raw) == 0 {
		return 0, nil, nil, nil, nil
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return 0, nil, nil, nil, err
	}
	if !isV2Snapshot(probe) {
		var flat map[string]float64
		if err := json.Unmarshal(raw, &flat); err != nil {
			return 0, nil, nil, nil, err
		}
		return flat["price"], nil, nil, flat, nil
	}
	var snap struct {
		Price     float64                 `json:"price"`
		Intervals map[string]intervalJSON `json:"intervals"`
		IndPrev   map[string]float64      `json:"ind_prev"`
		IndCur    map[string]float64      `json:"ind_cur"`
	}
	if err := json.Unmarshal(raw, &snap); err != nil {
		return 0, nil, nil, nil, err
	}
	intervals = make(map[string]*IntervalCandles, len(snap.Intervals))
	for iv, ij := range snap.Intervals {
		ic := &IntervalCandles{Interval: iv}
		for i, cl := range ij.Closes {
			var start time.Time
			if len(ij.Starts) == len(ij.Closes) && ij.Starts[i] != "" {
				if st, err := timefmt.ParseRFC3339(ij.Starts[i]); err == nil {
					start = st
				}
			}
			ic.Closes.AppendAt(start, cl)
		}
		if ij.Open != nil {
			bs, err := timefmt.ParseRFC3339(ij.Open.BucketStart)
			if err != nil {
				return 0, nil, nil, nil, err
			}
			lts, err := timefmt.ParseRFC3339(ij.Open.LastTickTS)
			if err != nil {
				return 0, nil, nil, nil, err
			}
			ic.Open = &OpenBucket{
				BucketStart: bs,
				Close:       ij.Open.Close,
				LastTickTS:  lts,
			}
		}
		intervals[iv] = ic
	}
	return snap.Price, intervals, snap.IndPrev, snap.IndCur, nil
}
