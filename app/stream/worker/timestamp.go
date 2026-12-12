package worker

import (
	"encoding/json"
	"fmt"
	"math"
	"time"
)

func parseWSTimestamp(v any) (time.Time, error) {
	switch t := v.(type) {
	case float64:
		return unixFloatToTime(t), nil
	case json.Number:
		f, err := t.Float64()
		if err != nil {
			return time.Time{}, err
		}
		return unixFloatToTime(f), nil
	case string:
		if sec, err := time.Parse(time.RFC3339Nano, t); err == nil {
			return sec.UTC(), nil
		}
		if sec, err := time.Parse(time.RFC3339, t); err == nil {
			return sec.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("unsupported timestamp")
}

func unixFloatToTime(sec float64) time.Time {
	whole, frac := math.Modf(sec)
	nsec := int64(math.Round(frac * 1e9))
	if nsec == 1_000_000_000 {
		whole++
		nsec = 0
	}
	return time.Unix(int64(whole), nsec).UTC()
}

// refineFeedTimestamp returns the tick time to evaluate and store.
//
// Twelve Data floors the price-event timestamp to the start of the minute on
// this plan: every tick between 12:43:00 and 12:43:59 arrives stamped 12:43:00,
// so triggered_at lagged detected_at by up to a minute (#37). For a
// minute-aligned feed timestamp the receive time is the best estimate of the
// tick time. It is clamped into [feed, feed+1min) so the tick stays in the
// same 1min/5min candle and ticks of one symbol stay in order. A feed
// timestamp that carries seconds is kept as is.
func refineFeedTimestamp(feed, recv time.Time) time.Time {
	feed = feed.UTC()
	if !feed.Equal(feed.Truncate(time.Minute)) {
		return feed
	}
	recv = recv.UTC().Truncate(time.Millisecond)
	if recv.Before(feed) {
		return feed
	}
	if last := feed.Add(time.Minute - time.Millisecond); recv.After(last) {
		return last
	}
	return recv
}
