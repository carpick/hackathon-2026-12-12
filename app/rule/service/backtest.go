package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/carpick/hackathon-2026-12-12/app/backtest"
	"github.com/carpick/hackathon-2026-12-12/app/engine"
)

// ErrMarketUnavailable means no Twelve Data client is configured. A backtest
// without market data must fail loudly, not look like a quiet window.
var ErrMarketUnavailable = errors.New("market data unavailable: TWELVEDATA_API_KEY is not configured")

func IsMarketUnavailable(err error) bool {
	return errors.Is(err, ErrMarketUnavailable)
}

// SetBacktest wires market data and optional clock for /backtest.
func (s *Service) SetBacktest(market backtest.MarketData, clock func() time.Time) {
	s.market = market
	s.clock = clock
}

func (s *Service) Backtest(ctx context.Context, userID, ruleID string, days int) ([]backtest.Alert, error) {
	if days <= 0 {
		return nil, validationError("days must be positive")
	}
	if days > MaxBacktestDays {
		return nil, validationError(fmt.Sprintf("days must be at most %d", MaxBacktestDays))
	}
	rule, err := s.repo.Get(ctx, userID, ruleID)
	if err != nil {
		return nil, err
	}
	cond, err := engine.ParseStoredCondition(rule.Condition)
	if err != nil {
		return nil, fmt.Errorf("stored rule invalid")
	}
	if ok, reason := engine.BacktestAllowed(cond, rule.Mode); !ok {
		return nil, validationError(reason)
	}
	if s.market == nil {
		return nil, ErrMarketUnavailable
	}
	now := time.Now().UTC()
	if s.clock != nil {
		now = s.clock().UTC()
	}
	var fields backtest.FieldData
	if fd, ok := s.market.(backtest.FieldData); ok {
		fields = fd
	}
	return backtest.Run(ctx, backtest.Rule{
		Symbols:   rule.Symbols,
		Condition: cond,
	}, backtest.Options{
		Days:   days,
		Now:    now,
		Market: s.market,
		Fields: fields,
	})
}

type validationError string

func (e validationError) Error() string { return string(e) }

func IsValidation(err error) bool {
	_, ok := err.(validationError)
	return ok
}

func ParseDays(raw string) (int, error) {
	if raw == "" {
		return 30, nil
	}
	d, err := strconv.Atoi(raw)
	if err != nil || d <= 0 {
		return 0, validationError("days must be a positive integer")
	}
	if d > MaxBacktestDays {
		return 0, validationError(fmt.Sprintf("days must be at most %d", MaxBacktestDays))
	}
	return d, nil
}

// MaxBacktestDays keeps the history request (days + indicator lookback) well under
// Twelve Data's 5000-bar outputsize limit.
const MaxBacktestDays = 1000
