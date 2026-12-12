package indicators

import "strconv"

// Candle is a single OHLCV bar (daily datetime is YYYY-MM-DD).
type Candle struct {
	Datetime string
	Open     float64
	High     float64
	Low      float64
	Close    float64
	Volume   float64
}

func Closes(candles []Candle) []float64 {
	out := make([]float64, len(candles))
	for i, c := range candles {
		out[i] = c.Close
	}
	return out
}

// ParseTwelveDataBar parses one values[] element from Twelve Data time_series JSON.
func ParseTwelveDataBar(m map[string]string) (Candle, error) {
	parse := func(key string) (float64, error) {
		s := m[key]
		if s == "" {
			return 0, nil
		}
		return strconv.ParseFloat(s, 64)
	}
	open, err := parse("open")
	if err != nil {
		return Candle{}, err
	}
	high, err := parse("high")
	if err != nil {
		return Candle{}, err
	}
	low, err := parse("low")
	if err != nil {
		return Candle{}, err
	}
	close, err := parse("close")
	if err != nil {
		return Candle{}, err
	}
	vol, err := parse("volume")
	if err != nil {
		return Candle{}, err
	}
	return Candle{
		Datetime: m["datetime"],
		Open:     open,
		High:     high,
		Low:      low,
		Close:    close,
		Volume:   vol,
	}, nil
}
