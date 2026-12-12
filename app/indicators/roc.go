package indicators

// ROC returns ((close[i]-close[i-period])/close[i-period])*100.
func ROC(closes []float64, period int) []float64 {
	n := len(closes)
	out := nanSlice(n)
	if period <= 0 || n <= period {
		return out
	}
	for i := period; i < n; i++ {
		prev := closes[i-period]
		if prev == 0 {
			continue
		}
		out[i] = ((closes[i] - prev) / prev) * 100
	}
	return out
}
