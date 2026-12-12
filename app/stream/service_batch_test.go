package stream

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"testing"

	alertrepo "github.com/carpick/hackathon-2026-12-12/app/alert/repository"
	rulerepo "github.com/carpick/hackathon-2026-12-12/app/rule/repository"
	streamrepo "github.com/carpick/hackathon-2026-12-12/app/stream/repository"
	"github.com/carpick/hackathon-2026-12-12/internal/storage"
	"github.com/carpick/hackathon-2026-12-12/internal/timefmt"
)

type failingStore struct {
	inner     *streamrepo.Repository
	failCount int
}

func (f *failingStore) LoadSymbolStates(ctx context.Context) ([]streamrepo.SymbolState, error) {
	return f.inner.LoadSymbolStates(ctx)
}

func (f *failingStore) LoadRuleStates(ctx context.Context) ([]streamrepo.RuleState, error) {
	return f.inner.LoadRuleStates(ctx)
}

func (f *failingStore) WithTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	if f.failCount > 0 {
		f.failCount--
		return errors.New("injected commit failure")
	}
	return f.inner.WithTx(ctx, fn)
}

func (f *failingStore) CommitBatch(ctx context.Context, tx *sql.Tx, batch streamrepo.PersistBatch) error {
	return f.inner.CommitBatch(ctx, tx, batch)
}

func (f *failingStore) DeleteRuleStatesByRuleID(ctx context.Context, ruleID string) error {
	return f.inner.DeleteRuleStatesByRuleID(ctx, ruleID)
}

func TestProcessEvalBatchRollbackOnCommitFailure(t *testing.T) {
	dir := t.TempDir()
	db, err := storage.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	inner := streamrepo.New(db.Writer, db.Reader)
	store := &failingStore{inner: inner, failCount: 1}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ruleRepo := rulerepo.New(db.Writer, db.Reader)
	alertRepo := alertrepo.New(db.Writer, db.Reader)
	svc := NewService(log, store, alertRepo, ruleRepo)
	if err := svc.Bootstrap(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	if err := svc.OnRuleCreated(context.Background(), rulerepo.Rule{
		RuleID:    "r1",
		UserID:    "u",
		Mode:      "stream",
		Symbols:   []string{"EVAL:RB"},
		Condition: []byte(`{"left":{"price":{}},"op":"gt","right":{"value":0}}`),
	}); err != nil {
		t.Fatal(err)
	}

	tick := Tick{
		Symbol:    "EVAL:RB",
		Price:     1,
		Timestamp: timefmt.ParseMust("2026-12-12T20:00:00.000Z"),
	}
	if _, err := svc.ProcessEvalBatch(context.Background(), []Tick{tick}); err == nil {
		t.Fatal("expected commit failure")
	}
	_, ok := svc.shards[shardFor("EVAL:RB")].lastTickTS("EVAL:RB")
	if ok {
		t.Fatal("shard state should roll back after failed commit")
	}

	if _, err := svc.ProcessEvalBatch(context.Background(), []Tick{tick}); err != nil {
		t.Fatalf("retry after rollback: %v", err)
	}
	_, ok = svc.shards[shardFor("EVAL:RB")].lastTickTS("EVAL:RB")
	if !ok {
		t.Fatal("expected state after successful commit")
	}
}
