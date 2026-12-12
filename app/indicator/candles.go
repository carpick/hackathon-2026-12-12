package indicator

import (
	"encoding/json"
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

// CloseRing stores closed bar closes in chronological order with bounded capacity.
type CloseRing struct {
	data []float64
}

func (r *CloseRing) Len() int { return len(r.data) }

func (r *CloseRing) Append(close float64) {
	if len(r.data) < CloseRingCapacity {
		r.data = append(r.data, close)
		return
	}
	copy(r.data, r.data[1:])
	r.data[CloseRingCapacity-1] = close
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
			c.Closes.Append(closed)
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

// CloneIntervalCandles deep-copies candle state.
func CloneIntervalCandles(c *IntervalCandles) *IntervalCandles {
	if c == nil {
		return nil
	}
	out := &IntervalCandles{Interval: c.Interval}
	out.Closes.data = append([]float64(nil), c.Closes.data...)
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

// ReplaceCloses replaces the ring with merged historical (older) + existing tail.
func ReplaceCloses(c *IntervalCandles, merged []float64) {
	if c == nil {
		return
	}
	c.Closes = CloseRing{}
	for _, cl := range merged {
		c.Closes.Append(cl)
	}
}

// MergeHistoricalCloses prepends older historical closes before the existing tail.
func MergeHistoricalCloses(existing, historical []float64) []float64 {
	if len(historical) == 0 {
		return existing
	}
	if len(existing) == 0 {
		out := make([]float64, len(historical))
		copy(out, historical)
		if len(out) > CloseRingCapacity {
			out = out[len(out)-CloseRingCapacity:]
		}
		return out
	}
	merged := make([]float64, 0, len(historical)+len(existing))
	merged = append(merged, historical...)
	merged = append(merged, existing...)
	if len(merged) > CloseRingCapacity {
		merged = merged[len(merged)-CloseRingCapacity:]
	}
	return merged
}

type intervalJSON struct {
	Closes []float64 `json:"closes"`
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

func DecodeSnapshot(raw []byte) (price float64, intervals map[string]*IntervalCandles, indPrev, indCur map[string]float64, err error) {
	if len(raw) == 0 {
		return 0, nil, nil, nil, nil
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return 0, nil, nil, nil, err
	}
	if _, ok := probe["intervals"]; !ok {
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
		for _, cl := range ij.Closes {
			ic.Closes.Append(cl)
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
