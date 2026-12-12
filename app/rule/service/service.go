package service

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/carpick/hackathon-2026-12-12/app/backtest"
	"github.com/carpick/hackathon-2026-12-12/app/engine"
	"github.com/carpick/hackathon-2026-12-12/app/rule/repository"
	"github.com/carpick/hackathon-2026-12-12/internal/ids"
	"github.com/carpick/hackathon-2026-12-12/internal/timefmt"
)

type Service struct {
	repo   *repository.Repository
	market backtest.MarketData
	clock  func() time.Time
}

func New(repo *repository.Repository) *Service {
	return &Service{repo: repo}
}

type RuleResponse struct {
	RuleID    string          `json:"rule_id"`
	Name      string          `json:"name"`
	Symbols   []string        `json:"symbols"`
	Condition json.RawMessage `json:"condition"`
}

func (s *Service) Create(ctx context.Context, userID string, body []byte) (string, error) {
	in, _, mode, err := engine.ValidateCreateRule(body)
	if err != nil {
		return "", validationError(err.Error())
	}
	ruleID, err := ids.NewRuleID()
	if err != nil {
		return "", err
	}
	now := timefmt.FormatUTC(timefmt.Now())
	err = s.repo.Create(ctx, repository.Rule{
		RuleID:    ruleID,
		UserID:    userID,
		Name:      in.Name,
		Symbols:   in.Symbols,
		Condition: in.Condition,
		Mode:      mode,
		CreatedAt: now,
	})
	if err != nil {
		return "", err
	}
	return ruleID, nil
}

func (s *Service) List(ctx context.Context, userID string) ([]RuleResponse, error) {
	rules, err := s.repo.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]RuleResponse, 0, len(rules))
	for _, r := range rules {
		out = append(out, RuleResponse{
			RuleID:    r.RuleID,
			Name:      r.Name,
			Symbols:   r.Symbols,
			Condition: r.Condition,
		})
	}
	return out, nil
}

func (s *Service) Delete(ctx context.Context, userID, ruleID string) error {
	return s.repo.Delete(ctx, userID, ruleID)
}

func (s *Service) GetForBacktest(ctx context.Context, userID, ruleID string) (repository.Rule, error) {
	return s.repo.Get(ctx, userID, ruleID)
}

func IsNotFound(err error) bool {
	return errors.Is(err, repository.ErrNotFound)
}
