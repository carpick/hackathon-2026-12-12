package backtest

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	dailysvc "github.com/carpick/hackathon-2026-12-12/app/daily/service"
	"github.com/carpick/hackathon-2026-12-12/app/engine"
	"github.com/carpick/hackathon-2026-12-12/app/indicators"
	"github.com/carpick/hackathon-2026-12-12/internal/twelvedata"
)

// MarketData loads daily candles for a symbol.
type MarketData interface {
	DailySeries(ctx context.Context, symbol string, outputsize int, lastClosed string) ([]indicators.Candle, error)
}

// FieldData optionally resolves fundamental field operands.
type FieldData interface {
	ResolveField(ctx context.Context, symbol, fieldRef string) (float64, bool, error)
}

// Alert is one backtest firing (triggered_at is YYYY-MM-DD).
type Alert struct {
	Symbol      string         `json:"symbol"`
	TriggeredAt string         `json:"triggered_at"`
	Values      map[string]any `json:"values"`
}

type Rule struct {
	Symbols   []string
	Condition engine.Condition
}

type Options struct {
	Days     int
	Now      time.Time
	Lookback int
	Market   MarketData
	Fields   FieldData
}

// Run evaluates the rule over the recent daily window per symbol.
func Run(ctx context.Context, rule Rule, opt Options) ([]Alert, error) {
	if opt.Days <= 0 {
		return nil, fmt.Errorf("days must be positive")
	}
	if opt.Market == nil {
		return nil, fmt.Errorf("market client required")
	}
	if opt.Now.IsZero() {
		opt.Now = time.Now().UTC()
	}
	lookback := opt.Lookback
	if lookback == 0 {
		lookback = indicators.MaxLookback(rule.Condition)
	}
	// Extra lookback history before the evaluation window warms indicators on day 1.
	outputsize := opt.Days + 2*lookback + 1

	out := []Alert{}
	for _, sym := range rule.Symbols {
		lastClosed := twelvedata.LastClosedDailyDate(opt.Now, sym)
		all, err := opt.Market.DailySeries(ctx, sym, outputsize, lastClosed)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", sym, err)
		}
		window := twelvedata.SelectWindow(all, sym, lastClosed, opt.Days)
		if len(window) == 0 {
			continue
		}
		alerts, err := walkSymbol(ctx, rule.Condition, sym, all, window, opt.Fields)
		if err != nil {
			return nil, err
		}
		out = append(out, alerts...)
	}
	return out, nil
}

func walkSymbol(ctx context.Context, cond engine.Condition, sym string, fullHistory, window []indicators.Candle, fields FieldData) ([]Alert, error) {
	out := []Alert{}
	matched := false
	var prev engine.EvalContext
	havePrev := false

	fieldPaths := dailysvc.CollectFieldPaths(cond)
	var fieldCtx engine.EvalContext
	if fields != nil && len(fieldPaths) > 0 {
		var err error
		fieldCtx, err = dailysvc.ResolveFields(ctx, fields, sym, fieldPaths)
		if err != nil {
			return nil, err
		}
	}

	if before := twelvedata.DayBefore(fullHistory, window[0].Datetime); before != "" {
		var err error
		prev, err = BuildContext(cond, fullHistory, before)
		if err != nil {
			return nil, err
		}
		dailysvc.MergeEvalContext(prev, fieldCtx)
		havePrev = true
		if engine.Eval(cond, prev, prev) {
			matched = true
		}
	}

	for _, bar := range window {
		cur, err := BuildContext(cond, fullHistory, bar.Datetime)
		if err != nil {
			return nil, err
		}
		dailysvc.MergeEvalContext(cur, fieldCtx)
		var prevCtx engine.EvalContext
		if havePrev {
			prevCtx = prev
		}
		fired := engine.Eval(cond, prevCtx, cur)
		if havePrev && fired && !matched {
			out = append(out, Alert{
				Symbol:      sym,
				TriggeredAt: bar.Datetime,
				Values:      SnapshotValues(cond, cur),
			})
			matched = true
		}
		if havePrev && !fired {
			matched = false
		}
		prev = cur
		havePrev = true
	}
	return out, nil
}

// BuildContext builds the evaluation context (price + 1day indicators) for the bar on date.
// Shared by /backtest and the live daily scheduler so both resolve identical context keys.
func BuildContext(cond engine.Condition, candles []indicators.Candle, date string) (engine.EvalContext, error) {
	ctx := engine.EvalContext{}
	// Price = close on date.
	for _, c := range candles {
		if c.Datetime == date {
			ctx["price"] = c.Close
			break
		}
	}
	_, ok := ctx["price"]
	if !ok {
		return ctx, nil
	}
	var walk func(engine.Condition) error
	walk = func(c engine.Condition) error {
		if c.News != nil {
			return nil
		}
		if c.Comparison {
			if err := addIndicatorOperands(c.Left, candles, date, ctx); err != nil {
				return err
			}
			return addIndicatorOperands(c.Right, candles, date, ctx)
		}
		for _, ch := range c.All {
			if err := walk(ch); err != nil {
				return err
			}
		}
		for _, ch := range c.Any {
			if err := walk(ch); err != nil {
				return err
			}
		}
		return nil
	}
	return ctx, walk(cond)
}

func addIndicatorOperands(raw json.RawMessage, candles []indicators.Candle, date string, ctx engine.EvalContext) error {
	op, err := engine.ParseOperand(raw)
	if err != nil {
		return err
	}
	if op.Indicator == nil || op.Indicator.Interval != "1day" {
		return nil
	}
	v, ok := indicators.ValueAtDate(candles, *op.Indicator, date)
	if !ok {
		return nil
	}
	key := engine.IndicatorContextKey(*op.Indicator)
	ctx[key] = v
	return nil
}

// SnapshotValues returns price plus every indicator value referenced by cond.
func SnapshotValues(cond engine.Condition, cur engine.EvalContext) map[string]any {
	values := map[string]any{}
	if _, ok := cur["price"]; ok {
		values["price"] = cur["price"]
	}
	collectIndicatorValues(cond, cur, values)
	return values
}

func collectIndicatorValues(c engine.Condition, cur engine.EvalContext, out map[string]any) {
	if c.News != nil {
		return
	}
	if c.Comparison {
		putIndicatorValue(c.Left, cur, out)
		putIndicatorValue(c.Right, cur, out)
		return
	}
	for _, ch := range c.All {
		collectIndicatorValues(ch, cur, out)
	}
	for _, ch := range c.Any {
		collectIndicatorValues(ch, cur, out)
	}
}

func putIndicatorValue(raw json.RawMessage, cur engine.EvalContext, out map[string]any) {
	op, err := engine.ParseOperand(raw)
	if err != nil || op.Indicator == nil {
		return
	}
	key := engine.IndicatorContextKey(*op.Indicator)
	if v, ok := cur[key]; ok {
		out[key] = v
	}
}
