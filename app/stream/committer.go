package stream

import (
	"context"
	"database/sql"
	"log/slog"
	"sync"
	"time"

	alertrepo "github.com/carpick/hackathon-2026-12-12/app/alert/repository"
	streamrepo "github.com/carpick/hackathon-2026-12-12/app/stream/repository"
	"github.com/carpick/hackathon-2026-12-12/internal/ids"
)

type committer struct {
	repo      stateStore
	alertRepo *alertrepo.Repository
	log       *slog.Logger
	now       func() time.Time

	mu      sync.Mutex
	pending persistAccum

	stop chan struct{}
	wg   sync.WaitGroup
}

type persistAccum struct {
	symbols map[string]streamrepo.SymbolState
	rules   map[rulePersistKey]streamrepo.RuleState
	alerts  []alertrepo.Alert
}

type rulePersistKey struct {
	ruleID string
	symbol string
}

func newPersistAccum() persistAccum {
	return persistAccum{
		symbols: make(map[string]streamrepo.SymbolState),
		rules:   make(map[rulePersistKey]streamrepo.RuleState),
	}
}

func newCommitter(repo stateStore, alert *alertrepo.Repository, log *slog.Logger, now func() time.Time) *committer {
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	c := &committer{
		repo:      repo,
		alertRepo: alert,
		log:       log,
		now:       now,
		stop:      make(chan struct{}),
		pending:   newPersistAccum(),
	}
	c.wg.Add(1)
	go c.loop()
	return c
}

func (c *committer) enqueue(res tickResult) {
	c.mu.Lock()
	if res.symbolUpdate != nil {
		c.pending.symbols[res.symbolUpdate.Symbol] = *res.symbolUpdate
	}
	for _, ru := range res.ruleUpdates {
		c.pending.rules[rulePersistKey{ru.RuleID, ru.Symbol}] = ru
	}
	c.pending.alerts = append(c.pending.alerts, res.alerts...)
	c.mu.Unlock()
}

// dropRule discards queued rule state and alerts for a deleted rule.
func (c *committer) dropRule(ruleID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k := range c.pending.rules {
		if k.ruleID == ruleID {
			delete(c.pending.rules, k)
		}
	}
	kept := c.pending.alerts[:0]
	for _, a := range c.pending.alerts {
		if a.RuleID != ruleID {
			kept = append(kept, a)
		}
	}
	c.pending.alerts = kept
}

func (c *committer) loop() {
	defer c.wg.Done()
	ticker := time.NewTicker(30 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-c.stop:
			c.flush(context.Background())
			return
		case <-ticker.C:
			c.flush(context.Background())
		}
	}
}

func (c *committer) stopAndFlush() {
	close(c.stop)
	c.wg.Wait()
}

func (c *committer) flush(ctx context.Context) {
	c.mu.Lock()
	if len(c.pending.symbols) == 0 && len(c.pending.rules) == 0 && len(c.pending.alerts) == 0 {
		c.mu.Unlock()
		return
	}
	batch := streamrepo.PersistBatch{}
	for _, s := range c.pending.symbols {
		batch.Symbols = append(batch.Symbols, s)
	}
	for _, r := range c.pending.rules {
		batch.RuleState = append(batch.RuleState, r)
	}
	alerts := append([]alertrepo.Alert(nil), c.pending.alerts...)
	c.pending = newPersistAccum()
	c.mu.Unlock()

	if err := c.repo.WithTx(ctx, func(tx *sql.Tx) error {
		if err := c.repo.CommitBatch(ctx, tx, batch); err != nil {
			return err
		}
		stampDetected(alerts, c.now().UTC())
		for _, a := range alerts {
			if _, err := insertAlertTx(ctx, tx, a); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		c.log.Error("group commit failed, re-queuing batch", "err", err, "symbols", len(batch.Symbols), "alerts", len(alerts))
		c.requeue(batch, alerts)
	}
}

// requeue puts a failed batch back without overwriting newer state that was enqueued
// while the transaction was running: only keys that are still absent are restored.
func (c *committer) requeue(batch streamrepo.PersistBatch, alerts []alertrepo.Alert) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, sym := range batch.Symbols {
		if _, newer := c.pending.symbols[sym.Symbol]; !newer {
			c.pending.symbols[sym.Symbol] = sym
		}
	}
	for _, rs := range batch.RuleState {
		k := rulePersistKey{rs.RuleID, rs.Symbol}
		if _, newer := c.pending.rules[k]; !newer {
			c.pending.rules[k] = rs
		}
	}
	// Failed alerts are older than anything enqueued since: keep them first.
	c.pending.alerts = append(alerts, c.pending.alerts...)
}

func insertAlertTx(ctx context.Context, tx *sql.Tx, a alertrepo.Alert) (bool, error) {
	values := string(a.Values)
	if values == "" {
		values = "{}"
	}
	if a.AlertID == "" {
		a.AlertID = ids.AlertID(a.RuleID, a.Symbol, a.TriggeredAt)
	}
	res, err := tx.ExecContext(ctx, `
		INSERT OR IGNORE INTO alerts (alert_id, rule_id, user_id, symbol, triggered_at, detected_at, values_json)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		a.AlertID, a.RuleID, a.UserID, a.Symbol, a.TriggeredAt, a.DetectedAt, values,
	)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}
