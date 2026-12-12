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

	mu      sync.Mutex
	pending persistAccum

	notify chan struct{}
	stop   chan struct{}
	wg     sync.WaitGroup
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

func newCommitter(repo stateStore, alert *alertrepo.Repository, log *slog.Logger) *committer {
	c := &committer{
		repo:      repo,
		alertRepo: alert,
		log:       log,
		notify:    make(chan struct{}, 1),
		stop:      make(chan struct{}),
		pending: persistAccum{
			symbols: make(map[string]streamrepo.SymbolState),
			rules:   make(map[rulePersistKey]streamrepo.RuleState),
		},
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
	select {
	case c.notify <- struct{}{}:
	default:
	}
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
		case <-c.notify:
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
	c.pending = persistAccum{
		symbols: make(map[string]streamrepo.SymbolState),
		rules:   make(map[rulePersistKey]streamrepo.RuleState),
	}
	c.mu.Unlock()

	if err := c.repo.WithTx(ctx, func(tx *sql.Tx) error {
		if err := c.repo.CommitBatch(ctx, tx, batch); err != nil {
			return err
		}
		for _, a := range alerts {
			if _, err := insertAlertTx(ctx, tx, a); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		c.log.Error("group commit failed, re-queuing batch", "err", err, "symbols", len(batch.Symbols), "alerts", len(alerts))
		c.mu.Lock()
		for _, sym := range batch.Symbols {
			c.pending.symbols[sym.Symbol] = sym
		}
		for _, rs := range batch.RuleState {
			c.pending.rules[rulePersistKey{rs.RuleID, rs.Symbol}] = rs
		}
		c.pending.alerts = append(c.pending.alerts, alerts...)
		c.mu.Unlock()
		select {
		case c.notify <- struct{}{}:
		default:
		}
	}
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
