package indicator_test

import (
	"testing"
	"time"

	"github.com/carpick/hackathon-2026-12-12/app/indicator"
)

func TestCorrectClosedBarUpdatesClose(t *testing.T) {
	c := &indicator.IntervalCandles{Interval: indicator.Interval1Min}
	base := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	_, _, _ = c.OnTick(10, base)
	_, didClose, _ := c.OnTick(11, base.Add(time.Minute))
	if !didClose {
		t.Fatal("expected bar close")
	}
	if !c.CorrectClosedBar(99, base.Add(30*time.Second)) {
		t.Fatal("expected correction in closed bucket")
	}
	bars := c.Closes.Bars()
	if len(bars) != 1 || bars[0].Close != 99 {
		t.Fatalf("close not updated: %+v", bars)
	}
	if c.CorrectClosedBar(1, base.Add(2*time.Minute)) {
		t.Fatal("open bucket must not be corrected via CorrectClosedBar")
	}
}
