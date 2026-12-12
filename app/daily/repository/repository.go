package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	rulerepo "github.com/carpick/hackathon-2026-12-12/app/rule/repository"
)

type Repository struct {
	w *sql.DB
	r *sql.DB
}

func New(writer, reader *sql.DB) *Repository {
	return &Repository{w: writer, r: reader}
}

func (repo *Repository) ListAllRules(ctx context.Context) ([]rulerepo.Rule, error) {
	rows, err := repo.r.QueryContext(ctx, `
SELECT rule_id, user_id, name, symbols_json, condition_json, mode, created_at
FROM rules ORDER BY created_at ASC, rule_id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []rulerepo.Rule
	for rows.Next() {
		var rule rulerepo.Rule
		var symbolsJSON, conditionJSON string
		if err := rows.Scan(&rule.RuleID, &rule.UserID, &rule.Name, &symbolsJSON, &conditionJSON, &rule.Mode, &rule.CreatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(symbolsJSON), &rule.Symbols); err != nil {
			return nil, err
		}
		rule.Condition = json.RawMessage(conditionJSON)
		out = append(out, rule)
	}
	if out == nil {
		out = []rulerepo.Rule{}
	}
	return out, rows.Err()
}

type RuleState struct {
	RuleID  string
	Symbol  string
	Matched bool
}

func (repo *Repository) GetRuleState(ctx context.Context, ruleID, symbol string) (RuleState, bool, error) {
	var matched int
	err := repo.r.QueryRowContext(ctx, `
SELECT matched FROM rule_states WHERE rule_id = ? AND symbol = ?`, ruleID, symbol).Scan(&matched)
	if err == sql.ErrNoRows {
		return RuleState{}, false, nil
	}
	if err != nil {
		return RuleState{}, false, err
	}
	return RuleState{RuleID: ruleID, Symbol: symbol, Matched: matched != 0}, true, nil
}

func (repo *Repository) SetRuleState(ctx context.Context, ruleID, symbol string, matched bool) error {
	m := 0
	if matched {
		m = 1
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := repo.w.ExecContext(ctx, `
INSERT INTO rule_states (rule_id, symbol, matched, updated_at)
VALUES (?, ?, ?, ?)
ON CONFLICT(rule_id, symbol) DO UPDATE SET matched=excluded.matched, updated_at=excluded.updated_at`,
		ruleID, symbol, m, now)
	return err
}

func (repo *Repository) MarkSeenNews(ctx context.Context, ruleID, symbol, newsKey, publishedAt string, seenAt time.Time) error {
	_, err := repo.w.ExecContext(ctx, `
INSERT OR IGNORE INTO seen_news (rule_id, symbol, news_key, published_at, seen_at)
VALUES (?, ?, ?, ?, ?)`,
		ruleID, symbol, newsKey, publishedAt, seenAt.UTC().Format(time.RFC3339))
	return err
}

func (repo *Repository) HasSeenNews(ctx context.Context, ruleID, symbol, newsKey string) (bool, error) {
	var one int
	err := repo.r.QueryRowContext(ctx, `
SELECT 1 FROM seen_news WHERE rule_id = ? AND symbol = ? AND news_key = ?`, ruleID, symbol, newsKey).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}
