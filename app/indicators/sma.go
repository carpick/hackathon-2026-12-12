package indicators

import "math"

// SMA returns simple moving average aligned with closes; warmup bars are NaN.
func SMA(closes []float64, period int) []float64 {
	n := len(closes)
	out := nanSlice(n)
	if period <= 0 || n < period {
		return out
	}
	var sum float64
	for i := 0; i < period; i++ {
		sum += closes[i]
	}
	out[period-1] = sum / float64(period)
	for i := period; i < n; i++ {
		sum += closes[i] - closes[i-period]
		out[i] = sum / float64(period)
	}
	return out
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}
