package stream

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"sync"
	"testing"

	alertrepo "github.com/carpick/hackathon-2026-12-12/app/alert/repository"
	rulerepo "github.com/carpick/hackathon-2026-12-12/app/rule/repository"
	streamrepo "github.com/carpick/hackathon-2026-12-12/app/stream/repository"
	"github.com/carpick/hackathon-2026-12-12/internal/storage"
)

func TestIndexConcurrentCreatesAllPresent(t *testing.T) {
	dir := t.TempDir()
	db, err := storage.Open(filepath.Join(dir, "idx.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := NewService(log, streamrepo.New(db.Writer, db.Reader), alertrepo.New(db.Writer, db.Reader), rulerepo.New(db.Writer, db.Reader))
	if err := svc.Bootstrap(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	cond := []byte(`{"left":{"price":{}},"op":"gt","right":{"value":0}}`)
	const n = 40
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			sym := "EVAL:" + itoaIdx(i)
			id := "rule-" + itoaIdx(i)
			if err := svc.OnRuleCreated(context.Background(), rulerepo.Rule{
				RuleID: id, UserID: "u", Mode: "stream", Symbols: []string{sym}, Condition: cond,
			}); err != nil {
				t.Errorf("create %s: %v", id, err)
			}
		}(i)
	}
	wg.Wait()

	idx := svc.index.load()
	total := 0
	for _, rules := range idx.BySymbol {
		total += len(rules)
	}
	if total != n {
		t.Fatalf("index has %d rules want %d", total, n)
	}
}

func itoaIdx(n int) string {
	if n == 0 {
		return "0"
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
