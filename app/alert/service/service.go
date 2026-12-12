package service

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/carpick/hackathon-2026-12-12/app/alert/repository"
	"github.com/carpick/hackathon-2026-12-12/internal/timefmt"
)

type Service struct {
	repo *repository.Repository
}

func New(repo *repository.Repository) *Service {
	return &Service{repo: repo}
}

type AlertResponse struct {
	AlertID     string          `json:"alert_id"`
	RuleID      string          `json:"rule_id"`
	Symbol      string          `json:"symbol"`
	TriggeredAt string          `json:"triggered_at"`
	DetectedAt  string          `json:"detected_at"`
	Values      json.RawMessage `json:"values"`
}

func (s *Service) List(ctx context.Context, userID, sinceRaw string) ([]AlertResponse, error) {
	since, err := timefmt.ParseRFC3339(sinceRaw)
	if err != nil {
		return nil, fmt.Errorf("since: invalid RFC3339 timestamp")
	}
	sinceFormatted := timefmt.FormatUTC(since)
	alerts, err := s.repo.ListSince(ctx, userID, sinceFormatted)
	if err != nil {
		return nil, err
	}
	out := make([]AlertResponse, 0, len(alerts))
	for _, a := range alerts {
		vals := a.Values
		if len(vals) == 0 {
			vals = json.RawMessage(`{}`)
		}
		out = append(out, AlertResponse{
			AlertID:     a.AlertID,
			RuleID:      a.RuleID,
			Symbol:      a.Symbol,
			TriggeredAt: a.TriggeredAt,
			DetectedAt:  a.DetectedAt,
			Values:      vals,
		})
	}
	return out, nil
}

func (s *Service) InsertDeterministic(ctx context.Context, a repository.Alert) (bool, error) {
	return s.repo.InsertIgnore(ctx, a)
}
