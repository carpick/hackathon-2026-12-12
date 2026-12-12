package indicators

// MACD computes MACD line, signal, and histogram (12, 26, 9 defaults in ComputeMACD).
type MACDOutput struct {
	MACD      []float64
	Signal    []float64
	Histogram []float64
}

func MACD(closes []float64, fastPeriod, slowPeriod, signalPeriod int) MACDOutput {
	n := len(closes)
	nan := nanSlice(n)
	if fastPeriod <= 0 || slowPeriod <= 0 || signalPeriod <= 0 || slowPeriod <= fastPeriod {
		return MACDOutput{MACD: nan, Signal: nan, Histogram: nan}
	}
	fast := EMA(closes, fastPeriod)
	slow := EMA(closes, slowPeriod)
	macdLine := nanSlice(n)
	for i := 0; i < n; i++ {
		if isFinite(fast[i]) && isFinite(slow[i]) {
			macdLine[i] = fast[i] - slow[i]
		}
	}
	// Signal EMA on macd line (seed with SMA of first signalPeriod finite macd values).
	signal := nanSlice(n)
	firstIdx := -1
	for i := 0; i < n; i++ {
		if isFinite(macdLine[i]) {
			firstIdx = i
			break
		}
	}
	if firstIdx < 0 || firstIdx+signalPeriod > n {
		return MACDOutput{MACD: macdLine, Signal: signal, Histogram: nan}
	}
	var sum float64
	for i := firstIdx; i < firstIdx+signalPeriod; i++ {
		sum += macdLine[i]
	}
	signal[firstIdx+signalPeriod-1] = sum / float64(signalPeriod)
	k := 2.0 / float64(signalPeriod+1)
	for i := firstIdx + signalPeriod; i < n; i++ {
		if !isFinite(macdLine[i]) {
			continue
		}
		prev := signal[i-1]
		if !isFinite(prev) {
			continue
		}
		signal[i] = macdLine[i]*k + prev*(1-k)
	}
	hist := nanSlice(n)
	for i := 0; i < n; i++ {
		if isFinite(macdLine[i]) && isFinite(signal[i]) {
			hist[i] = macdLine[i] - signal[i]
		}
	}
	return MACDOutput{MACD: macdLine, Signal: signal, Histogram: hist}
}
