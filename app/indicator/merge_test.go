package indicator_test

import (
	"testing"
	"time"

	"github.com/carpick/hackathon-2026-12-12/app/indicator"
)

func bar(min int, close float64) indicator.Bar {
	return indicator.Bar{Start: time.Date(2026, 12, 12, 10, min, 0, 0, time.UTC), Close: close}
}

func TestMergeHistoricalBarsDedupesAndFillsGaps(t *testing.T) {
	// Local bars: 10:03 is partial (process started mid-bar), 10:04 complete.
	// History: 10:00..10:04 (overlaps local). 10:05 is the local open bucket.
	local := []indicator.Bar{bar(3, 99), bar(4, 4)}
	hist := []indicator.Bar{bar(0, 0), bar(1, 1), bar(2, 2), bar(3, 3), bar(4, 44), bar(5, 55)}
	open := time.Date(2026, 12, 12, 10, 5, 0, 0, time.UTC)

	got := indicator.MergeHistoricalBars(local, hist, open)
	want := []float64{0, 1, 2, 3, 44}
	if len(got) != len(want) {
		t.Fatalf("got %d bars want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		if got[i].Close != w {
			t.Fatalf("bar %d close %v want %v (history must win, no duplicates)", i, got[i].Close, w)
		}
	}
}

func TestMergeHistoricalBarsBackfillsDowntimeGap(t *testing.T) {
	// Persisted bars up to 10:01, restart at 10:06 (open bucket); local bar 10:06 not closed.
	local := []indicator.Bar{bar(0, 0), bar(1, 1)}
	hist := []indicator.Bar{bar(1, 1), bar(2, 2), bar(3, 3), bar(4, 4), bar(5, 5)}
	got := indicator.MergeHistoricalBars(local, hist, time.Date(2026, 12, 12, 10, 6, 0, 0, time.UTC))
	if len(got) != 6 {
		t.Fatalf("want 6 contiguous bars, got %+v", got)
	}
	for i := range got {
		if got[i].Close != float64(i) {
			t.Fatalf("bar %d = %v", i, got[i].Close)
		}
	}
}

func TestMergeHistoricalBarsKeepsLocalWithoutHistory(t *testing.T) {
	local := []indicator.Bar{bar(0, 7)}
	if got := indicator.MergeHistoricalBars(local, nil, time.Time{}); len(got) != 1 || got[0].Close != 7 {
		t.Fatalf("got %+v", got)
	}
}

func TestSnapshotRoundTripKeepsBarStarts(t *testing.T) {
	c := &indicator.IntervalCandles{Interval: indicator.Interval1Min}
	base := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	for i := 0; i < 3; i++ {
		c.OnTick(float64(i), base.Add(time.Duration(i)*time.Minute))
	}
	raw, err := indicator.EncodeSnapshot(2, map[string]*indicator.IntervalCandles{indicator.Interval1Min: c}, nil, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	_, ivs, _, _, err := indicator.DecodeSnapshot(raw)
	if err != nil {
		t.Fatal(err)
	}
	bars := ivs[indicator.Interval1Min].Closes.Bars()
	if len(bars) != 2 || !bars[0].Start.Equal(base) || !bars[1].Start.Equal(base.Add(time.Minute)) {
		t.Fatalf("bar starts lost: %+v", bars)
	}
}
