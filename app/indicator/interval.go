package indicator

import "time"

const (
	Interval1Min = "1min"
	Interval5Min = "5min"
	Interval1H   = "1h"
)

var StreamIntervals = []string{Interval1Min, Interval5Min, Interval1H}

// BucketStart returns the UTC candle bucket start for ts at the given interval.
func BucketStart(ts time.Time, interval string) time.Time {
	ts = ts.UTC()
	switch interval {
	case Interval1Min:
		return ts.Truncate(time.Minute)
	case Interval5Min:
		return ts.Truncate(5 * time.Minute)
	case Interval1H:
		return ts.Truncate(time.Hour)
	default:
		return ts
	}
}
