package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

var ErrNotFound = errors.New("rule not found")

type Rule struct {
	RuleID    string
	UserID    string
	Name      string
	Symbols   []string
	Condition json.RawMessage
	Mode      string
	CreatedAt string
}

type Repository struct {
	writer *sql.DB
	reader *sql.DB
}

func New(writer, reader *sql.DB) *Repository {
	return &Repository{writer: writer, reader: reader}
}

func (r *Repository) Create(ctx context.Context, rule Rule) error {
	symbolsJSON, err := json.Marshal(rule.Symbols)
	if err != nil {
		return err
	}
	_, err = r.writer.ExecContext(ctx, `
		INSERT INTO rules (rule_id, user_id, name, symbols_json, condition_json, mode, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		rule.RuleID, rule.UserID, rule.Name, string(symbolsJSON), string(rule.Condition), rule.Mode, rule.CreatedAt,
	)
	return err
}

func (r *Repository) ListByUser(ctx context.Context, userID string) ([]Rule, error) {
	rows, err := r.reader.QueryContext(ctx, `
		SELECT rule_id, user_id, name, symbols_json, condition_json, mode, created_at
		FROM rules WHERE user_id = ? ORDER BY created_at ASC, rule_id ASC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Rule
	for rows.Next() {
		var rule Rule
		var symbolsJSON string
		var conditionJSON string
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
		out = []Rule{}
	}
	return out, rows.Err()
}

func (r *Repository) Get(ctx context.Context, userID, ruleID string) (Rule, error) {
	var rule Rule
	var symbolsJSON, conditionJSON string
	err := r.reader.QueryRowContext(ctx, `
		SELECT rule_id, user_id, name, symbols_json, condition_json, mode, created_at
		FROM rules WHERE rule_id = ?`, ruleID).
		Scan(&rule.RuleID, &rule.UserID, &rule.Name, &symbolsJSON, &conditionJSON, &rule.Mode, &rule.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Rule{}, ErrNotFound
	}
	if err != nil {
		return Rule{}, err
	}
	if rule.UserID != userID {
		return Rule{}, ErrNotFound
	}
	if err := json.Unmarshal([]byte(symbolsJSON), &rule.Symbols); err != nil {
		return Rule{}, err
	}
	rule.Condition = json.RawMessage(conditionJSON)
	return rule, nil
}

func (r *Repository) ListByMode(ctx context.Context, mode string) ([]Rule, error) {
	rows, err := r.reader.QueryContext(ctx, `
		SELECT rule_id, user_id, name, symbols_json, condition_json, mode, created_at
		FROM rules WHERE mode = ? ORDER BY created_at ASC, rule_id ASC`, mode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanRules(rows)
}

func (r *Repository) GetByID(ctx context.Context, ruleID string) (Rule, error) {
	var rule Rule
	var symbolsJSON, conditionJSON string
	err := r.reader.QueryRowContext(ctx, `
		SELECT rule_id, user_id, name, symbols_json, condition_json, mode, created_at
		FROM rules WHERE rule_id = ?`, ruleID).
		Scan(&rule.RuleID, &rule.UserID, &rule.Name, &symbolsJSON, &conditionJSON, &rule.Mode, &rule.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Rule{}, ErrNotFound
	}
	if err != nil {
		return Rule{}, err
	}
	if err := json.Unmarshal([]byte(symbolsJSON), &rule.Symbols); err != nil {
		return Rule{}, err
	}
	rule.Condition = json.RawMessage(conditionJSON)
	return rule, nil
}

func scanRules(rows *sql.Rows) ([]Rule, error) {
	var out []Rule
	for rows.Next() {
		var rule Rule
		var symbolsJSON string
		var conditionJSON string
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
		out = []Rule{}
	}
	return out, rows.Err()
}

// Delete removes a rule and its per-rule state (edge-trigger state, seen news) in one
// transaction. Alerts are kept as history.
func (r *Repository) Delete(ctx context.Context, userID, ruleID string) error {
	tx, err := r.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `DELETE FROM rules WHERE rule_id = ? AND user_id = ?`, ruleID, userID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM rule_states WHERE rule_id = ?`, ruleID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM seen_news WHERE rule_id = ?`, ruleID); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteByID removes a rule regardless of owner (compensation when wiring a just-created
// rule into the stream index fails).
func (r *Repository) DeleteByID(ctx context.Context, ruleID string) error {
	_, err := r.writer.ExecContext(ctx, `DELETE FROM rules WHERE rule_id = ?`, ruleID)
	return err
}
