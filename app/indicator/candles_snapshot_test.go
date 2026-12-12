package indicator_test

import (
	"testing"
	"time"

	"github.com/carpick/hackathon-2026-12-12/app/indicator"
)

const rsi5m14 = "indicator:rsi:5min:14"

func TestDecodeSnapshotV2WithoutIntervalsIndMaps(t *testing.T) {
	raw := []byte(`{"v":2,"price":1.0789,"ind_prev":{"indicator:rsi:5min:14":49.43527936390704},"ind_cur":{"indicator:rsi:5min:14":49.43527936390704}}`)
	price, intervals, indPrev, indCur, err := indicator.DecodeSnapshot(raw)
	if err != nil {
		t.Fatal(err)
	}
	if price != 1.0789 {
		t.Fatalf("price %v want 1.0789", price)
	}
	if intervals != nil && len(intervals) != 0 {
		t.Fatalf("expected no intervals, got %+v", intervals)
	}
	if len(indPrev) != 1 || indPrev[rsi5m14] != 49.43527936390704 {
		t.Fatalf("indPrev %+v", indPrev)
	}
	if len(indCur) != 1 || indCur[rsi5m14] != 49.43527936390704 {
		t.Fatalf("indCur %+v", indCur)
	}
}

func TestDecodeSnapshotV2PriceOnly(t *testing.T) {
	raw := []byte(`{"v":2,"price":47768.6}`)
	price, intervals, indPrev, indCur, err := indicator.DecodeSnapshot(raw)
	if err != nil {
		t.Fatal(err)
	}
	if price != 47768.6 {
		t.Fatalf("price %v", price)
	}
	if intervals != nil && len(intervals) != 0 {
		t.Fatalf("intervals %+v", intervals)
	}
	if indPrev != nil && len(indPrev) != 0 {
		t.Fatalf("indPrev %+v", indPrev)
	}
	if indCur != nil && len(indCur) != 0 {
		t.Fatalf("indCur %+v", indCur)
	}
	if indCur != nil {
		if _, ok := indCur["v"]; ok {
			t.Fatal("v leaked into indCur")
		}
	}
}

func TestDecodeSnapshotV2WithIntervals(t *testing.T) {
	c := &indicator.IntervalCandles{Interval: indicator.Interval1Min}
	base := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	for i := 0; i < 3; i++ {
		c.OnTick(float64(i), base.Add(time.Duration(i)*time.Minute))
	}
	indPrev := map[string]float64{rsi5m14: 40}
	indCur := map[string]float64{rsi5m14: 41}
	raw, err := indicator.EncodeSnapshot(99.5, map[string]*indicator.IntervalCandles{indicator.Interval1Min: c}, indPrev, indCur, true)
	if err != nil {
		t.Fatal(err)
	}
	price, intervals, gotPrev, gotCur, err := indicator.DecodeSnapshot(raw)
	if err != nil {
		t.Fatal(err)
	}
	if price != 99.5 {
		t.Fatalf("price %v", price)
	}
	if intervals == nil || intervals[indicator.Interval1Min] == nil {
		t.Fatal("missing interval candles")
	}
	if len(gotPrev) != 1 || gotPrev[rsi5m14] != 40 {
		t.Fatalf("indPrev %+v", gotPrev)
	}
	if len(gotCur) != 1 || gotCur[rsi5m14] != 41 {
		t.Fatalf("indCur %+v", gotCur)
	}
}

func TestDecodeSnapshotLegacyFlat(t *testing.T) {
	raw := []byte(`{"price":42.5}`)
	price, intervals, indPrev, indCur, err := indicator.DecodeSnapshot(raw)
	if err != nil {
		t.Fatal(err)
	}
	if price != 42.5 {
		t.Fatalf("price %v", price)
	}
	if intervals != nil && len(intervals) != 0 {
		t.Fatalf("intervals %+v", intervals)
	}
	if indPrev != nil && len(indPrev) != 0 {
		t.Fatalf("indPrev %+v", indPrev)
	}
	if indCur == nil || indCur["price"] != 42.5 {
		t.Fatalf("legacy indCur %+v", indCur)
	}
}

func TestEncodeDecodeRoundTripV2NoIntervals(t *testing.T) {
	ind := map[string]float64{rsi5m14: 50}
	raw, err := indicator.EncodeSnapshot(1.5, nil, ind, ind, false)
	if err != nil {
		t.Fatal(err)
	}
	price, intervals, indPrev, indCur, err := indicator.DecodeSnapshot(raw)
	if err != nil {
		t.Fatal(err)
	}
	if price != 1.5 {
		t.Fatalf("price %v", price)
	}
	if intervals != nil && len(intervals) != 0 {
		t.Fatalf("intervals %+v", intervals)
	}
	if len(indPrev) != 1 || len(indCur) != 1 {
		t.Fatalf("ind maps %+v %+v", indPrev, indCur)
	}
}
