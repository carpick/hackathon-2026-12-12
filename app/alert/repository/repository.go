package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/carpick/hackathon-2026-12-12/internal/ids"
)

type Alert struct {
	AlertID     string
	RuleID      string
	UserID      string
	Symbol      string
	TriggeredAt string
	DetectedAt  string
	Values      json.RawMessage
}

type Repository struct {
	writer *sql.DB
	reader *sql.DB
}

func New(writer, reader *sql.DB) *Repository {
	return &Repository{writer: writer, reader: reader}
}

func (r *Repository) InsertIgnore(ctx context.Context, a Alert) (bool, error) {
	if a.AlertID == "" {
		a.AlertID = ids.AlertID(a.RuleID, a.Symbol, a.TriggeredAt)
	}
	values := string(a.Values)
	if values == "" {
		values = "{}"
	}
	res, err := r.writer.ExecContext(ctx, `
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

func (r *Repository) ListSince(ctx context.Context, userID, since string) ([]Alert, error) {
	rows, err := r.reader.QueryContext(ctx, `
		SELECT alert_id, rule_id, user_id, symbol, triggered_at, detected_at, values_json
		FROM alerts
		WHERE user_id = ? AND detected_at >= ?
		ORDER BY detected_at ASC, alert_id ASC`, userID, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Alert
	for rows.Next() {
		var a Alert
		var valuesJSON string
		if err := rows.Scan(&a.AlertID, &a.RuleID, &a.UserID, &a.Symbol, &a.TriggeredAt, &a.DetectedAt, &valuesJSON); err != nil {
			return nil, err
		}
		a.Values = json.RawMessage(valuesJSON)
		out = append(out, a)
	}
	if out == nil {
		out = []Alert{}
	}
	return out, rows.Err()
}

var ErrDuplicate = errors.New("duplicate alert")
