package stream

import (
	"testing"
	"time"

	alertrepo "github.com/carpick/hackathon-2026-12-12/app/alert/repository"
	streamrepo "github.com/carpick/hackathon-2026-12-12/app/stream/repository"
)

// A failed group commit must not overwrite state enqueued while it was running.
func TestCommitterRequeueKeepsNewerState(t *testing.T) {
	c := &committer{pending: newPersistAccum()}
	c.pending.symbols["X"] = streamrepo.SymbolState{Symbol: "X", LastTickTS: "new"}
	c.pending.rules[rulePersistKey{"r", "X"}] = streamrepo.RuleState{RuleID: "r", Symbol: "X", Matched: false, UpdatedAt: "new"}
	c.pending.alerts = []alertrepo.Alert{{AlertID: "later"}}

	failed := streamrepo.PersistBatch{
		Symbols: []streamrepo.SymbolState{
			{Symbol: "X", LastTickTS: "old"},
			{Symbol: "Y", LastTickTS: "old"},
		},
		RuleState: []streamrepo.RuleState{
			{RuleID: "r", Symbol: "X", Matched: true, UpdatedAt: "old"},
			{RuleID: "r", Symbol: "Y", Matched: true, UpdatedAt: "old"},
		},
	}
	c.requeue(failed, []alertrepo.Alert{{AlertID: "earlier"}})

	if got := c.pending.symbols["X"].LastTickTS; got != "new" {
		t.Fatalf("symbol X overwritten with stale state: %s", got)
	}
	if got := c.pending.symbols["Y"].LastTickTS; got != "old" {
		t.Fatalf("symbol Y not re-queued: %q", got)
	}
	if rs := c.pending.rules[rulePersistKey{"r", "X"}]; rs.UpdatedAt != "new" || rs.Matched {
		t.Fatalf("rule state X overwritten: %+v", rs)
	}
	if _, ok := c.pending.rules[rulePersistKey{"r", "Y"}]; !ok {
		t.Fatal("rule state Y not re-queued")
	}
	if len(c.pending.alerts) != 2 || c.pending.alerts[0].AlertID != "earlier" {
		t.Fatalf("alerts order %+v", c.pending.alerts)
	}
}

func TestCommitterDropRule(t *testing.T) {
	c := &committer{pending: newPersistAccum()}
	c.pending.rules[rulePersistKey{"gone", "X"}] = streamrepo.RuleState{RuleID: "gone", Symbol: "X"}
	c.pending.rules[rulePersistKey{"keep", "X"}] = streamrepo.RuleState{RuleID: "keep", Symbol: "X"}
	c.pending.alerts = []alertrepo.Alert{{RuleID: "gone"}, {RuleID: "keep"}}
	c.dropRule("gone")
	if len(c.pending.rules) != 1 || len(c.pending.alerts) != 1 || c.pending.alerts[0].RuleID != "keep" {
		t.Fatalf("dropRule left %+v / %+v", c.pending.rules, c.pending.alerts)
	}
}

// Rolling back an eval batch restores only the batch's symbols, not the whole shard.
func TestShardRestoreOnlyTouchesSnapshotSymbols(t *testing.T) {
	sh := newShard()
	defer sh.close()
	sh.symbols["EVAL:A"] = &symbolMem{hasState: true, lastPrice: 1}
	sh.symbols["LIVE"] = &symbolMem{hasState: true, lastPrice: 10}
	sh.ruleMatched[ruleKey{"r", "EVAL:A"}] = false
	sh.ruleMatched[ruleKey{"r2", "LIVE"}] = false

	snap := sh.snapshot(map[string]struct{}{"EVAL:A": {}, "EVAL:NEW": {}})

	// Batch mutates its symbols; a concurrent live tick mutates LIVE.
	sh.symbols["EVAL:A"].lastPrice = 2
	sh.symbols["EVAL:NEW"] = &symbolMem{hasState: true, lastPrice: 3}
	sh.ruleMatched[ruleKey{"r", "EVAL:A"}] = true
	sh.symbols["LIVE"].lastPrice = 11
	sh.ruleMatched[ruleKey{"r2", "LIVE"}] = true

	sh.restore(snap)

	if sh.symbols["EVAL:A"].lastPrice != 1 || sh.ruleMatched[ruleKey{"r", "EVAL:A"}] {
		t.Fatal("batch symbol not rolled back")
	}
	if _, ok := sh.symbols["EVAL:NEW"]; ok {
		t.Fatal("symbol first seen in the failed batch must be removed")
	}
	if sh.symbols["LIVE"].lastPrice != 11 || !sh.ruleMatched[ruleKey{"r2", "LIVE"}] {
		t.Fatal("rollback clobbered concurrent live state")
	}
}

func TestStampDetectedAtCommitTime(t *testing.T) {
	now := time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC)
	alerts := []alertrepo.Alert{
		{TriggeredAt: "2026-12-12T14:59:00.000Z", DetectedAt: "stale"},
		{TriggeredAt: "2026-12-12T16:00:00.000Z"},
	}
	stampDetected(alerts, now)
	if alerts[0].DetectedAt != "2026-12-12T15:00:00.000Z" {
		t.Fatalf("detected_at %s", alerts[0].DetectedAt)
	}
	if alerts[1].DetectedAt != "2026-12-12T16:00:00.000Z" {
		t.Fatalf("detected_at must not precede triggered_at: %s", alerts[1].DetectedAt)
	}
}
