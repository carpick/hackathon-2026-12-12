package stream

import (
	"context"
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

func TestBootstrapV2SnapshotWithoutIntervals(t *testing.T) {
	dir := t.TempDir()
	db, err := storage.Open(filepath.Join(dir, "boot.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	sym := "LIVE:EURUSD"
	cond := `{"left":{"indicator":{"name":"rsi","interval":"5min","time_period":14}},"op":"lt","right":{"value":30}}`
	created := timefmt.FormatUTC(timefmt.ParseMust("2026-12-12T10:00:00.000Z"))
	if _, err := db.Writer.Exec(`INSERT INTO rules (rule_id, user_id, name, symbols_json, condition_json, mode, created_at)
		VALUES ('r-boot', 'u', 'rsi', ?, ?, 'stream', ?)`, `["`+sym+`"]`, cond, created); err != nil {
		t.Fatal(err)
	}

	snap := `{"v":2,"price":1.0789,"ind_prev":{"indicator:rsi:5min:14":49.43527936390704},"ind_cur":{"indicator:rsi:5min:14":49.43527936390704}}`
	updated := timefmt.FormatUTC(timefmt.ParseMust("2026-12-12T12:00:00.000Z"))
	if _, err := db.Writer.Exec(`INSERT INTO symbol_state (symbol, last_tick_ts, snapshot_json, updated_at)
		VALUES (?, ?, ?, ?)`, sym, "2026-12-12T12:00:00.000Z", snap, updated); err != nil {
		t.Fatal(err)
	}

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := NewService(log, streamrepo.New(db.Writer, db.Reader), alertrepo.New(db.Writer, db.Reader), rulerepo.New(db.Writer, db.Reader))
	if err := svc.Bootstrap(context.Background()); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	defer svc.Close()

	sh := svc.shards[shardFor(sym)]
	sh.mu.Lock()
	mem := sh.symbols[sym]
	sh.mu.Unlock()
	if mem == nil {
		t.Fatal("symbol not loaded")
	}
	if mem.lastPrice != 1.0789 {
		t.Fatalf("lastPrice %v", mem.lastPrice)
	}
	const rsiKey = "indicator:rsi:5min:14"
	if mem.indCur[rsiKey] != 49.43527936390704 {
		t.Fatalf("indCur %+v", mem.indCur)
	}
	if mem.indPrev[rsiKey] != 49.43527936390704 {
		t.Fatalf("indPrev %+v", mem.indPrev)
	}
}
