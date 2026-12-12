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

func (c *IntervalCandles) OnTick(price float64, ts time.Time) (closed float64, didClose bool) {
	bucket := BucketStart(ts, c.Interval)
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
		return closed, didClose
	}
	c.Open.Close = price
	c.Open.LastTickTS = ts.UTC()
	return 0, false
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

// MarshalIntervals encodes per-interval candle state for symbol_state.snapshot_json.
func MarshalIntervals(intervals map[string]*IntervalCandles) map[string]intervalJSON {
	out := make(map[string]intervalJSON, len(intervals))
	for iv, c := range intervals {
		if c == nil {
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
	return out
}

func EncodeSnapshot(price float64, intervals map[string]*IntervalCandles) ([]byte, error) {
	wrapper := struct {
		V         int                     `json:"v"`
		Price     float64                 `json:"price"`
		Intervals map[string]intervalJSON `json:"intervals"`
	}{
		V:         2,
		Price:     price,
		Intervals: MarshalIntervals(intervals),
	}
	return json.Marshal(wrapper)
}

func DecodeSnapshot(raw []byte) (price float64, intervals map[string]*IntervalCandles, err error) {
	if len(raw) == 0 {
		return 0, nil, nil
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return 0, nil, err
	}
	if _, ok := probe["intervals"]; !ok {
		var flat map[string]float64
		if err := json.Unmarshal(raw, &flat); err != nil {
			return 0, nil, err
		}
		return flat["price"], nil, nil
	}
	var snap struct {
		Price     float64                 `json:"price"`
		Intervals map[string]intervalJSON `json:"intervals"`
	}
	if err := json.Unmarshal(raw, &snap); err != nil {
		return 0, nil, err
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
				return 0, nil, err
			}
			lts, err := timefmt.ParseRFC3339(ij.Open.LastTickTS)
			if err != nil {
				return 0, nil, err
			}
			ic.Open = &OpenBucket{
				BucketStart: bs,
				Close:       ij.Open.Close,
				LastTickTS:  lts,
			}
		}
		intervals[iv] = ic
	}
	return snap.Price, intervals, nil
}

// WarmupPrepend replaces ring content with historical closes plus any existing tail.
func WarmupPrepend(ic *IntervalCandles, historical []float64) {
	if ic == nil || len(historical) == 0 {
		return
	}
	ic.Closes = CloseRing{}
	for _, c := range historical {
		ic.Closes.Append(c)
	}
}
