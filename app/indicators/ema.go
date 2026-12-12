package indicators

// EMA uses SMA over the first period values as seed, then k = 2/(period+1).
func EMA(closes []float64, period int) []float64 {
	n := len(closes)
	out := nanSlice(n)
	if period <= 0 || n < period {
		return out
	}
	sma := SMA(closes, period)
	out[period-1] = sma[period-1]
	if !isFinite(out[period-1]) {
		return out
	}
	k := 2.0 / float64(period+1)
	for i := period; i < n; i++ {
		out[i] = closes[i]*k + out[i-1]*(1-k)
	}
	return out
}
