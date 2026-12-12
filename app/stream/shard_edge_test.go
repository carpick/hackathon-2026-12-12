package stream

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	alertrepo "github.com/carpick/hackathon-2026-12-12/app/alert/repository"
	"github.com/carpick/hackathon-2026-12-12/app/engine"
	"github.com/carpick/hackathon-2026-12-12/app/indicator"
	rulerepo "github.com/carpick/hackathon-2026-12-12/app/rule/repository"
	streamrepo "github.com/carpick/hackathon-2026-12-12/app/stream/repository"
	"github.com/carpick/hackathon-2026-12-12/internal/storage"
	"github.com/carpick/hackathon-2026-12-12/internal/timefmt"
)

func testStreamIndex(t *testing.T, sym string, condJSON string) *RuleIndex {
	t.Helper()
	cond, err := engine.ParseStoredCondition(json.RawMessage(condJSON))
	if err != nil {
		t.Fatal(err)
	}
	idx, err := buildIndex([]rulerepo.Rule{{
		RuleID: "r1", UserID: "u", Mode: engine.ModeStream, Symbols: []string{sym}, Condition: json.RawMessage(condJSON),
	}})
	if err != nil {
		t.Fatal(err)
	}
	_ = cond
	return idx
}

func TestCrossingOnlyOnBarCloseNotIntraCandle(t *testing.T) {
	sh := newShard()
	defer sh.close()
	sym := "EVAL:XC"
	cond := `{"all":[{"left":{"price":{}},"op":"gt","right":{"value":105}},{"left":{"indicator":{"name":"sma","interval":"5min","time_period":3}},"op":"crosses_above","right":{"value":100}}]}`
	idx := testStreamIndex(t, sym, cond)
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	base := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)

	// Warm 5min closes: SMA(3) becomes meaningful; last close pushes SMA from below 100 to above 100.
	ticks := []struct {
		price float64
		at    time.Time
	}{
		{80, base},
		{80, base.Add(5 * time.Minute)},
		{80, base.Add(10 * time.Minute)},
		{130, base.Add(15 * time.Minute)}, // bar close: SMA crosses 100, price 130 > 105 would match but cross is only edge
	}
	for _, tk := range ticks {
		sh.processSync(Tick{Symbol: sym, Price: tk.price, Timestamp: tk.at}, idx, now, false)
	}
	res := sh.processSync(Tick{Symbol: sym, Price: 130, Timestamp: base.Add(15*time.Minute + 30*time.Second)}, idx, now, false)
	if len(res.alerts) != 0 {
		t.Fatalf("intra-candle tick must not fire crosses_above composite, got alerts %+v", res.alerts)
	}

	// Price-only level in same composite should also not fire without cross on this tick.
	res2 := sh.processSync(Tick{Symbol: sym, Price: 106, Timestamp: base.Add(16 * time.Minute)}, idx, now, false)
	if len(res2.alerts) != 0 {
		t.Fatalf("expected no alert when SMA cross was on prior bar only, got %+v", res2.alerts)
	}
}

func TestLevelComparisonStillTrueIntraCandle(t *testing.T) {
	sh := newShard()
	defer sh.close()
	sym := "EVAL:XL"
	cond := `{"all":[{"left":{"price":{}},"op":"gt","right":{"value":105}},{"left":{"indicator":{"name":"sma","interval":"5min","time_period":3}},"op":"gt","right":{"value":100}}]}`
	idx := testStreamIndex(t, sym, cond)
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	base := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)

	seq := []struct {
		price float64
		at    time.Time
	}{
		{110, base},
		{110, base.Add(5 * time.Minute)},
		{110, base.Add(10 * time.Minute)},
		{102, base.Add(15 * time.Minute)},
	}
	for _, tk := range seq {
		sh.processSync(Tick{Symbol: sym, Price: tk.price, Timestamp: tk.at}, idx, now, false)
	}
	res := sh.processSync(Tick{Symbol: sym, Price: 106, Timestamp: base.Add(15*time.Minute + 45*time.Second)}, idx, now, false)
	if len(res.alerts) != 1 {
		t.Fatalf("expected alert when price crosses 105 while sma level still > 100, got %+v", res.alerts)
	}
}

func TestMultiIntervalCrossOnlyOnClosingInterval(t *testing.T) {
	sh := newShard()
	defer sh.close()
	sym := "EVAL:MI"
	cond := `{"left":{"indicator":{"name":"sma","interval":"1min","time_period":2}},"op":"crosses_above","right":{"value":15}}`
	idx := testStreamIndex(t, sym, cond)
	// Also register 5min SMA on the symbol so both indicators are tracked.
	idx2 := testStreamIndex(t, sym, `{"left":{"indicator":{"name":"sma","interval":"5min","time_period":2}},"op":"gt","right":{"value":0}}`)
	idx.IndicatorSpecs[sym] = append(idx.IndicatorSpecs[sym], idx2.IndicatorSpecs[sym]...)
	idx.NeedsIntraday[sym] = struct{}{}

	now := time.Date(2026, 12, 12, 11, 0, 0, 0, time.UTC)
	base := time.Date(2026, 12, 12, 11, 0, 0, 0, time.UTC)
	for _, tk := range []struct {
		price float64
		at    time.Time
	}{
		{10, base},
		{10, base.Add(time.Minute)},
		{10, base.Add(2 * time.Minute)},
		{22, base.Add(3 * time.Minute)},
	} {
		sh.processSync(Tick{Symbol: sym, Price: tk.price, Timestamp: tk.at}, idx, now, false)
	}
	// 1min close at 11:04; 5min bucket (11:00) still open.
	res := sh.processSync(Tick{Symbol: sym, Price: 30, Timestamp: base.Add(4 * time.Minute)}, idx, now, false)
	if len(res.alerts) != 1 {
		t.Fatalf("expected 1min cross alert, got %d", len(res.alerts))
	}
	mem := sh.symbols[sym]
	key5 := indicator.Spec{IndicatorOperand: engine.IndicatorOperand{Name: "sma", Interval: indicator.Interval5Min, TimePeriod: 2}}.Key()
	if mem.indPrev[key5] != mem.indCur[key5] {
		t.Fatalf("5min sma must not change on 1min-only close: prev=%v cur=%v", mem.indPrev[key5], mem.indCur[key5])
	}
}

func TestLiveClosedBarCorrectionReplay(t *testing.T) {
	sh := newShard()
	defer sh.close()
	sym := "EVAL:CR"
	cond := `{"left":{"indicator":{"name":"sma","interval":"1min","time_period":2}},"op":"gt","right":{"value":0}}`
	idx := testStreamIndex(t, sym, cond)
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	base := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)

	sh.processSync(Tick{Symbol: sym, Price: 10, Timestamp: base}, idx, now, true)
	sh.processSync(Tick{Symbol: sym, Price: 11, Timestamp: base.Add(time.Minute)}, idx, now, true)
	sh.processSync(Tick{Symbol: sym, Price: 12, Timestamp: base.Add(2 * time.Minute)}, idx, now, true)
	lastTS, _ := sh.lastTickTS(sym)
	if lastTS != timefmt.FormatUTC(base.Add(2*time.Minute)) {
		t.Fatalf("lastTS %s", lastTS)
	}

	sh.processSync(Tick{Symbol: sym, Price: 100, Timestamp: base.Add(30 * time.Second)}, idx, now, true)
	lastTS2, _ := sh.lastTickTS(sym)
	if lastTS2 != lastTS {
		t.Fatalf("correction must not regress lastTickTS: %s -> %s", lastTS, lastTS2)
	}
	mem := sh.symbols[sym]
	bars := mem.candles[indicator.Interval1Min].Closes.Bars()
	if len(bars) < 1 || bars[0].Close != 100 {
		t.Fatalf("closed bar not corrected: %+v", bars)
	}
}

func TestPersistedSnapshotKeepsIntervalsAfterNonClosingTick(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "snap.db")
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	db1, err := storage.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	ruleRepo := rulerepo.New(db1.Writer, db1.Reader)
	stateRepo1 := streamrepo.New(db1.Writer, db1.Reader)
	svc1 := NewService(log, stateRepo1, alertrepo.New(db1.Writer, db1.Reader), ruleRepo)
	if err := svc1.Bootstrap(context.Background()); err != nil {
		t.Fatal(err)
	}

	cond := []byte(`{"left":{"indicator":{"name":"sma","interval":"1min","time_period":2}},"op":"gt","right":{"value":0}}`)
	sym := "EVAL:SNAP"
	ruleID := "snap-rule"
	if err := ruleRepo.Create(context.Background(), rulerepo.Rule{
		RuleID: ruleID, UserID: "u", Mode: engine.ModeStream, Symbols: []string{sym}, Condition: cond, Name: "snap",
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc1.OnRuleCreated(context.Background(), rulerepo.Rule{
		RuleID: ruleID, UserID: "u", Mode: engine.ModeStream, Symbols: []string{sym}, Condition: cond,
	}); err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 12, 12, 13, 0, 0, 0, time.UTC)
	batch := []Tick{
		{Symbol: sym, Price: 10, Timestamp: base},
		{Symbol: sym, Price: 11, Timestamp: base.Add(time.Minute)},
		{Symbol: sym, Price: 12, Timestamp: base.Add(time.Minute + 30*time.Second)},
	}
	if _, err := svc1.ProcessEvalBatch(context.Background(), batch); err != nil {
		t.Fatal(err)
	}
	closesBefore := svc1.IntervalCloseCountForTest(sym, indicator.Interval1Min)

	syms, err := stateRepo1.LoadSymbolStates(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var snapJSON json.RawMessage
	for _, st := range syms {
		if st.Symbol == sym {
			snapJSON = st.Snapshot
		}
	}
	if len(snapJSON) == 0 || !strings.Contains(string(snapJSON), `"intervals"`) {
		t.Fatalf("persisted snapshot missing intervals: %s", snapJSON)
	}
	svc1.Close()

	db2, err := storage.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db2.Close()
	_ = db1.Close()
	svc2 := NewService(log, streamrepo.New(db2.Writer, db2.Reader), alertrepo.New(db2.Writer, db2.Reader), rulerepo.New(db2.Writer, db2.Reader))
	if err := svc2.Bootstrap(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer svc2.Close()
	if svc2.IntervalCloseCountForTest(sym, indicator.Interval1Min) != closesBefore {
		t.Fatalf("restart lost closed bars: got %d want %d", svc2.IntervalCloseCountForTest(sym, indicator.Interval1Min), closesBefore)
	}
}
