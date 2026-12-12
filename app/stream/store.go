package stream

import (
	"context"
	"database/sql"

	streamrepo "github.com/carpick/hackathon-2026-12-12/app/stream/repository"
)

type stateStore interface {
	LoadSymbolStates(ctx context.Context) ([]streamrepo.SymbolState, error)
	LoadRuleStates(ctx context.Context) ([]streamrepo.RuleState, error)
	WithTx(ctx context.Context, fn func(tx *sql.Tx) error) error
	CommitBatch(ctx context.Context, tx *sql.Tx, batch streamrepo.PersistBatch) error
	DeleteRuleStatesByRuleID(ctx context.Context, ruleID string) error
}
