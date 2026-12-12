package repository

import (
	"context"
	"database/sql"
	"encoding/json"
)

type SymbolState struct {
	Symbol     string
	LastTickTS string
	Snapshot   json.RawMessage
	UpdatedAt  string
}

type RuleState struct {
	RuleID    string
	Symbol    string
	Matched   bool
	UpdatedAt string
}

type Repository struct {
	writer *sql.DB
	reader *sql.DB
}

func New(writer, reader *sql.DB) *Repository {
	return &Repository{writer: writer, reader: reader}
}

func (r *Repository) LoadSymbolStates(ctx context.Context) ([]SymbolState, error) {
	rows, err := r.reader.QueryContext(ctx, `
		SELECT symbol, last_tick_ts, snapshot_json, updated_at FROM symbol_state`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SymbolState
	for rows.Next() {
		var s SymbolState
		var snap string
		if err := rows.Scan(&s.Symbol, &s.LastTickTS, &snap, &s.UpdatedAt); err != nil {
			return nil, err
		}
		s.Snapshot = json.RawMessage(snap)
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repository) LoadRuleStates(ctx context.Context) ([]RuleState, error) {
	rows, err := r.reader.QueryContext(ctx, `
		SELECT rule_id, symbol, matched, updated_at FROM rule_states`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RuleState
	for rows.Next() {
		var s RuleState
		var matched int
		if err := rows.Scan(&s.RuleID, &s.Symbol, &matched, &s.UpdatedAt); err != nil {
			return nil, err
		}
		s.Matched = matched != 0
		out = append(out, s)
	}
	return out, rows.Err()
}

type PersistBatch struct {
	Symbols   []SymbolState
	RuleState []RuleState
}

func (r *Repository) CommitBatch(ctx context.Context, tx *sql.Tx, batch PersistBatch) error {
	for _, s := range batch.Symbols {
		snap := string(s.Snapshot)
		if snap == "" {
			snap = "{}"
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO symbol_state (symbol, last_tick_ts, snapshot_json, updated_at)
			VALUES (?, ?, ?, ?)
			ON CONFLICT(symbol) DO UPDATE SET
				last_tick_ts = excluded.last_tick_ts,
				snapshot_json = excluded.snapshot_json,
				updated_at = excluded.updated_at`,
			s.Symbol, s.LastTickTS, snap, s.UpdatedAt,
		); err != nil {
			return err
		}
	}
	for _, rs := range batch.RuleState {
		matched := 0
		if rs.Matched {
			matched = 1
		}
		// Skip rules deleted while this write was queued (no orphan rule_states).
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO rule_states (rule_id, symbol, matched, updated_at)
			SELECT ?, ?, ?, ?
			WHERE EXISTS (SELECT 1 FROM rules WHERE rule_id = ?)
			ON CONFLICT(rule_id, symbol) DO UPDATE SET
				matched = excluded.matched,
				updated_at = excluded.updated_at`,
			rs.RuleID, rs.Symbol, matched, rs.UpdatedAt, rs.RuleID,
		); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) DeleteRuleStatesByRuleID(ctx context.Context, ruleID string) error {
	_, err := r.writer.ExecContext(ctx, `DELETE FROM rule_states WHERE rule_id = ?`, ruleID)
	return err
}
func (r *Repository) WithTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := r.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}
