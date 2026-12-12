package indicators

// RSI uses Wilder smoothing (RMA): initial average over period, then
// (prev*(period-1)+cur)/period.
func RSI(closes []float64, period int) []float64 {
	n := len(closes)
	out := nanSlice(n)
	if period <= 0 || n <= period {
		return out
	}
	var gainSum, lossSum float64
	for i := 1; i <= period; i++ {
		chg := closes[i] - closes[i-1]
		if chg > 0 {
			gainSum += chg
		} else {
			lossSum += -chg
		}
	}
	avgGain := gainSum / float64(period)
	avgLoss := lossSum / float64(period)
	out[period] = rsiFromAvgs(avgGain, avgLoss)
	for i := period + 1; i < n; i++ {
		chg := closes[i] - closes[i-1]
		var g, l float64
		if chg > 0 {
			g = chg
		} else {
			l = -chg
		}
		avgGain = (avgGain*float64(period-1) + g) / float64(period)
		avgLoss = (avgLoss*float64(period-1) + l) / float64(period)
		out[i] = rsiFromAvgs(avgGain, avgLoss)
	}
	return out
}

func rsiFromAvgs(avgGain, avgLoss float64) float64 {
	if avgLoss == 0 {
		if avgGain == 0 {
			return 0
		}
		return 100
	}
	rs := avgGain / avgLoss
	return 100 - (100 / (1 + rs))
}
