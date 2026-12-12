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
