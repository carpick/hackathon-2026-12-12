package indicators

// BBands uses population standard deviation over each window.
type BBandsOutput struct {
	Upper  []float64
	Middle []float64
	Lower  []float64
}

func BBands(closes []float64, period int, sdMult float64) BBandsOutput {
	n := len(closes)
	nan := nanSlice(n)
	if period <= 0 || sdMult <= 0 {
		return BBandsOutput{Upper: nan, Middle: nan, Lower: nan}
	}
	middle := SMA(closes, period)
	upper := nanSlice(n)
	lower := nanSlice(n)
	for i := period - 1; i < n; i++ {
		if !isFinite(middle[i]) {
			continue
		}
		window := closes[i-period+1 : i+1]
		sd := populationStdDev(window)
		if !isFinite(sd) {
			continue
		}
		upper[i] = middle[i] + sdMult*sd
		lower[i] = middle[i] - sdMult*sd
	}
	return BBandsOutput{Upper: upper, Middle: middle, Lower: lower}
}
