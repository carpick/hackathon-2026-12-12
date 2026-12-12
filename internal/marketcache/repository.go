package marketcache

import (
	"context"
	"database/sql"
	"time"
)

type Repository struct {
	w *sql.DB
}

func New(writer *sql.DB) *Repository {
	return &Repository{w: writer}
}

func (r *Repository) Get(ctx context.Context, key string) ([]byte, bool, error) {
	var payload string
	err := r.w.QueryRowContext(ctx, `SELECT payload_json FROM market_cache WHERE cache_key = ? AND expires_at > ?`, key, time.Now().UTC().Format(time.RFC3339)).Scan(&payload)
	if err == sql.ErrNoRows {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return []byte(payload), true, nil
}

func (r *Repository) Put(ctx context.Context, key string, payload []byte, fetchedAt time.Time) error {
	expires := fetchedAt.UTC().Add(24 * time.Hour).Format(time.RFC3339)
	_, err := r.w.ExecContext(ctx, `
INSERT INTO market_cache (cache_key, payload_json, fetched_at, expires_at)
VALUES (?, ?, ?, ?)
ON CONFLICT(cache_key) DO UPDATE SET payload_json=excluded.payload_json, fetched_at=excluded.fetched_at, expires_at=excluded.expires_at`,
		key, string(payload), fetchedAt.UTC().Format(time.RFC3339), expires)
	return err
}
