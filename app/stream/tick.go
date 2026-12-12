package stream

import "time"

// Tick is one price observation for a symbol.
type Tick struct {
	Symbol    string
	Price     float64
	Timestamp time.Time
}
