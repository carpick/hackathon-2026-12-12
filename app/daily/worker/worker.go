package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"time"

	alertrepo "github.com/carpick/hackathon-2026-12-12/app/alert/repository"
	"github.com/carpick/hackathon-2026-12-12/app/backtest"
	dailyrepo "github.com/carpick/hackathon-2026-12-12/app/daily/repository"
	dailysvc "github.com/carpick/hackathon-2026-12-12/app/daily/service"
	"github.com/carpick/hackathon-2026-12-12/app/engine"
	"github.com/carpick/hackathon-2026-12-12/app/indicators"
	"github.com/carpick/hackathon-2026-12-12/internal/ids"
	"github.com/carpick/hackathon-2026-12-12/internal/timefmt"
	"github.com/carpick/hackathon-2026-12-12/internal/twelvedata"
)

// Market provides scheduler data access.
type Market interface {
	backtest.MarketData
	dailysvc.FieldSource
	FetchNews(ctx context.Context, symbol string) ([]twelvedata.Article, error)
	NewsDisabled() bool
}

type Config struct {
	PollInterval time.Duration
	Concurrency  int
	Now          func() time.Time
}

type Worker struct {
	log    *slog.Logger
	cfg    Config
	db     *sql.DB
	repo   *dailyrepo.Repository
	alerts *alertrepo.Repository
	market Market

	mu      sync.Mutex
	lastRun map[string]time.Time
	series  sync.Map // symbol -> []indicators.Candle warmed this tick
	fields  sync.Map // symbol|fieldPath -> cachedField
	done    chan struct{}
}

type cachedField struct {
	val float64
	ok  bool
}

func New(log *slog.Logger, db *sql.DB, daily *dailyrepo.Repository, alerts *alertrepo.Repository, market Market, cfg Config) *Worker {
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 15 * time.Second
	}
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = 8
	}
	if cfg.Now == nil {
		cfg.Now = func() time.Time { return time.Now().UTC() }
	}
	return &Worker{
		log:     log,
		cfg:     cfg,
		db:      db,
		repo:    daily,
		alerts:  alerts,
		market:  market,
		lastRun: make(map[string]time.Time),
		done:    make(chan struct{}),
	}
}

// Run polls until ctx is cancelled.
func (w *Worker) Run(ctx context.Context) {
	defer close(w.done)
	t := time.NewTicker(w.cfg.PollInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			_ = w.tick(ctx)
		}
	}
}

// Wait blocks until Run returns after ctx cancellation.
func (w *Worker) Wait() {
	<-w.done
}

// Tick runs one scheduler iteration (exported for tests).
func (w *Worker) Tick(ctx context.Context) error {
	return w.tick(ctx)
}

func (w *Worker) tick(ctx context.Context) error {
	w.series = sync.Map{}
	w.fields = sync.Map{}
	rules, err := w.loadRules(ctx)
	if err != nil {
		w.log.Error("worker load rules", "err", err)
		return err
	}
	needs := collectNeeds(rules)
	ordered := prioritizeNeeds(needs, w.cfg.Now(), w.lastFetched)
	// Needs are started in priority order; up to Concurrency fetches run at once
	// (the Twelve Data client enforces the per-minute credit budget).
	sem := make(chan struct{}, w.cfg.Concurrency)
	var wg sync.WaitGroup
	for _, need := range ordered {
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return ctx.Err()
		}
		wg.Add(1)
		go func(need DataNeed) {
			defer wg.Done()
			defer func() { <-sem }()
			if err := w.refresh(ctx, need); err != nil && ctx.Err() == nil {
				w.log.Debug("refresh", "need", need.Key(), "err", err)
			}
		}(need)
	}
	wg.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	for _, pr := range rules {
		switch pr.Rule.Mode {
		case engine.ModeDaily:
			w.evalDailyRule(ctx, pr)
		case engine.ModeNews:
			w.evalNewsRule(ctx, pr)
		}
	}
	return nil
}

func (w *Worker) lastFetched(key string) time.Time {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.lastRun[key]
}

func (w *Worker) markFetched(key string, at time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.lastRun[key] = at
}

func (w *Worker) loadRules(ctx context.Context) ([]parsedRule, error) {
	raw, err := w.repo.ListAllRules(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]parsedRule, 0, len(raw))
	for _, r := range raw {
		cond, err := engine.ParseStoredCondition(r.Condition)
		if err != nil {
			continue
		}
		out = append(out, parsedRule{Rule: r, Condition: cond})
	}
	return out, nil
}

func prioritizeNeeds(needs map[string]DataNeed, now time.Time, last func(string) time.Time) []DataNeed {
	type item struct {
		need  DataNeed
		stale time.Duration
	}
	items := make([]item, 0, len(needs))
	for key, n := range needs {
		lf := last(key)
		stale := now.Sub(lf)
		if lf.IsZero() {
			stale = 24 * time.Hour
		}
		items = append(items, item{need: n, stale: stale})
	}
	// Simple priority: candles > fields > news; tie-break by staleness.
	priority := func(k DataKind) int {
		switch k {
		case KindDailyCandles:
			return 3
		case KindField:
			return 2
		case KindNews:
			return 1
		default:
			return 0
		}
	}
	for i := 0; i < len(items); i++ {
		for j := i + 1; j < len(items); j++ {
			pi, pj := priority(items[i].need.Kind), priority(items[j].need.Kind)
			swap := pj > pi || (pj == pi && items[j].stale > items[i].stale)
			if swap {
				items[i], items[j] = items[j], items[i]
			}
		}
	}
	out := make([]DataNeed, len(items))
	for i, it := range items {
		out[i] = it.need
	}
	return out
}

func (w *Worker) refresh(ctx context.Context, need DataNeed) error {
	now := w.cfg.Now()
	switch need.Kind {
	case KindDailyCandles:
		lastClosed := twelvedata.LastClosedDailyDate(now, need.Symbol)
		candles, err := w.market.DailySeries(ctx, need.Symbol, 120, lastClosed)
		if err == nil {
			w.series.Store(need.Symbol, candles)
			w.markFetched(need.Key(), now)
		}
		return err
	case KindField:
		v, ok, err := w.market.ResolveField(ctx, need.Symbol, need.Field)
		if err == nil {
			w.fields.Store(need.Symbol+"|"+need.Field, cachedField{val: v, ok: ok})
			w.markFetched(need.Key(), now)
		}
		return err
	case KindNews:
		if w.market.NewsDisabled() {
			return nil
		}
		_, err := w.market.FetchNews(ctx, need.Symbol)
		if err == nil {
			w.markFetched(need.Key(), now)
		}
		return err
	default:
		return nil
	}
}

func (w *Worker) evalDailyRule(ctx context.Context, pr parsedRule) {
	now := w.cfg.Now()
	for _, sym := range pr.Rule.Symbols {
		lastClosed := twelvedata.LastClosedDailyDate(now, sym)
		var candles []indicators.Candle
		if v, ok := w.series.Load(sym); ok {
			candles, _ = v.([]indicators.Candle)
		} else {
			var err error
			candles, err = w.market.DailySeries(ctx, sym, 120, lastClosed)
			if err != nil || len(candles) == 0 {
				continue
			}
		}
		if len(candles) == 0 {
			continue
		}
		if !candleOnDate(candles, lastClosed) {
			continue
		}
		date := lastClosed
		prevDate := twelvedata.DayBefore(candles, date)
		if prevDate == "" {
			continue
		}
		fieldPaths := dailysvc.CollectFieldPaths(pr.Condition)
		fields := w.cachedFields(sym, fieldPaths)
		cur, err := backtest.BuildContext(pr.Condition, candles, date)
		if err != nil {
			continue
		}
		dailysvc.MergeEvalContext(cur, fields)
		prev, err := backtest.BuildContext(pr.Condition, candles, prevDate)
		if err != nil {
			continue
		}
		dailysvc.MergeEvalContext(prev, fields)

		fired := engine.Eval(pr.Condition, prev, cur)
		st, have, _ := w.repo.GetRuleState(ctx, pr.Rule.RuleID, sym)
		wasMatched := have && st.Matched
		if fired && !wasMatched {
			values, _ := json.Marshal(backtest.SnapshotValues(pr.Condition, cur))
			if err := w.persistDailyFiring(ctx, pr, sym, date, values, true); err != nil {
				w.log.Debug("daily alert", "err", err)
				continue
			}
			continue
		}
		if !fired && wasMatched {
			_ = w.repo.SetRuleState(ctx, pr.Rule.RuleID, sym, false)
		}
	}
}

// dailyTriggeredAt renders a daily bar date (YYYY-MM-DD) as an RFC 3339 UTC timestamp
// (bar date at 00:00 UTC) so /alerts uses one timestamp format for every mode.
func dailyTriggeredAt(date string) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	return timefmt.FormatUTC(t)
}

// detectedAt is stamped inside the write transaction: the single writer connection
// serializes commits, so detected_at order matches visibility order for `since` polling.
func (w *Worker) detectedAt(triggered time.Time) string {
	now := w.cfg.Now().UTC()
	if now.Before(triggered) {
		now = triggered
	}
	return timefmt.FormatUTC(now)
}

func (w *Worker) persistDailyFiring(ctx context.Context, pr parsedRule, sym, date string, values json.RawMessage, matched bool) error {
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	triggeredAt := dailyTriggeredAt(date)
	triggeredT, _ := timefmt.ParseRFC3339(triggeredAt)
	detected := w.detectedAt(triggeredT)
	// alert_id stays keyed on the bar date for stable dedupe across versions.
	alertID := ids.AlertID(pr.Rule.RuleID, sym, date)
	_, err = tx.ExecContext(ctx, `
INSERT OR IGNORE INTO alerts (alert_id, rule_id, user_id, symbol, triggered_at, detected_at, values_json)
VALUES (?, ?, ?, ?, ?, ?, ?)`,
		alertID, pr.Rule.RuleID, pr.Rule.UserID, sym, triggeredAt, detected, string(values))
	if err != nil {
		return err
	}
	m := 0
	if matched {
		m = 1
	}
	now := timefmt.FormatUTC(w.cfg.Now())
	_, err = tx.ExecContext(ctx, `
INSERT INTO rule_states (rule_id, symbol, matched, updated_at)
VALUES (?, ?, ?, ?)
ON CONFLICT(rule_id, symbol) DO UPDATE SET matched=excluded.matched, updated_at=excluded.updated_at`,
		pr.Rule.RuleID, sym, m, now)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func candleOnDate(candles []indicators.Candle, date string) bool {
	for _, c := range candles {
		if c.Datetime == date {
			return true
		}
	}
	return false
}

func (w *Worker) evalNewsRule(ctx context.Context, pr parsedRule) {
	if w.market.NewsDisabled() {
		return
	}
	keyword := newsContains(pr.Condition)
	ruleStart, _ := time.Parse(time.RFC3339, pr.Rule.CreatedAt)
	for _, sym := range pr.Rule.Symbols {
		articles, err := w.market.FetchNews(ctx, sym)
		if err != nil {
			continue
		}
		for _, art := range articles {
			if keyword != "" && !matchesNews(keyword, art.Title, art.Summary) {
				continue
			}
			if !ruleStart.IsZero() && art.PublishedAt.Before(ruleStart) {
				continue
			}
			seen, err := w.repo.HasSeenNews(ctx, pr.Rule.RuleID, sym, art.Key)
			if err != nil || seen {
				continue
			}
			if err := w.emitNewsAlert(ctx, pr, sym, art); err != nil {
				w.log.Debug("news alert", "err", err)
			}
		}
	}
}

func matchesNews(keyword, title, summary string) bool {
	kw := strings.ToLower(keyword)
	return strings.Contains(strings.ToLower(title), kw) || strings.Contains(strings.ToLower(summary), kw)
}

func (w *Worker) emitNewsAlert(ctx context.Context, pr parsedRule, sym string, art twelvedata.Article) error {
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	triggered := timefmt.FormatUTC(art.PublishedAt)
	detected := w.detectedAt(art.PublishedAt.UTC())
	alertID := ids.NewsAlertID(pr.Rule.RuleID, sym, art.Key)
	values, _ := json.Marshal(map[string]any{
		"title":   art.Title,
		"summary": art.Summary,
		"url":     art.URL,
	})
	_, err = tx.ExecContext(ctx, `
INSERT OR IGNORE INTO alerts (alert_id, rule_id, user_id, symbol, triggered_at, detected_at, values_json)
VALUES (?, ?, ?, ?, ?, ?, ?)`,
		alertID, pr.Rule.RuleID, pr.Rule.UserID, sym, triggered, detected, string(values))
	if err != nil {
		return err
	}
	now := w.cfg.Now().UTC()
	_, err = tx.ExecContext(ctx, `
INSERT OR IGNORE INTO seen_news (rule_id, symbol, news_key, published_at, seen_at)
VALUES (?, ?, ?, ?, ?)`,
		pr.Rule.RuleID, sym, art.Key, triggered, timefmt.FormatUTC(now))
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (w *Worker) cachedFields(sym string, paths []string) engine.EvalContext {
	out := engine.EvalContext{}
	for _, p := range paths {
		if v, ok := w.fields.Load(sym + "|" + p); ok {
			cf := v.(cachedField)
			if cf.ok {
				out["field:"+p] = cf.val
			}
			continue
		}
	}
	return out
}
