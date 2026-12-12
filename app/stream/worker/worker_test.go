package worker_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	alertrepo "github.com/carpick/hackathon-2026-12-12/app/alert/repository"
	rulerepo "github.com/carpick/hackathon-2026-12-12/app/rule/repository"
	"github.com/carpick/hackathon-2026-12-12/app/stream"
	streamrepo "github.com/carpick/hackathon-2026-12-12/app/stream/repository"
	"github.com/carpick/hackathon-2026-12-12/app/stream/worker"
	"github.com/carpick/hackathon-2026-12-12/internal/storage"
	"github.com/coder/websocket"
)

func TestWorkerSubscribeHeartbeatReconnect(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	dbPath := filepath.Join(t.TempDir(), "w.db")

	db, err := storage.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ruleRepo := rulerepo.New(db.Writer, db.Reader)
	alertRepo := alertrepo.New(db.Writer, db.Reader)
	stateRepo := streamrepo.New(db.Writer, db.Reader)
	svc := stream.NewService(log, stateRepo, alertRepo, ruleRepo)
	if err := svc.Bootstrap(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	var mu sync.Mutex
	active := map[string]struct{}{}
	disconnect := make(chan struct{}, 1)
	session := 0

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		mu.Lock()
		session++
		s := session
		mu.Unlock()
		go handleMockWS(t, conn, active, &mu, disconnect, s)
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	w := worker.New(log, "test-key", svc)
	w.SetDial(func(ctx context.Context, _ string) (*websocket.Conn, error) {
		c, _, err := websocket.Dial(ctx, wsURL, nil)
		return c, err
	})
	w.Start()

	if err := svc.OnRuleCreated(context.Background(), rulerepo.Rule{
		RuleID:    "r1",
		UserID:    "u",
		Mode:      "stream",
		Symbols:   []string{"EUR/USD"},
		Condition: json.RawMessage(`{"left":{"price":{}},"op":"gt","right":{"value":0}}`),
	}); err != nil {
		t.Fatal(err)
	}

	deadline := time.After(3 * time.Second)
	for {
		mu.Lock()
		n := len(active)
		mu.Unlock()
		if n >= 1 {
			break
		}
		select {
		case <-deadline:
			t.Fatal("subscribe timeout")
		case <-time.After(30 * time.Millisecond):
		}
	}

	disconnect <- struct{}{}
	time.Sleep(2 * time.Second)

	mu.Lock()
	n := len(active)
	sess := session
	mu.Unlock()
	if sess < 2 {
		t.Fatalf("expected reconnect, sessions=%d", sess)
	}
	if n < 1 {
		t.Fatalf("expected resubscribe after reconnect, active=%d", n)
	}
	w.Stop()
}

func handleMockWS(t *testing.T, conn *websocket.Conn, active map[string]struct{}, mu *sync.Mutex, disconnect chan struct{}, session int) {
	t.Helper()
	defer conn.Close(websocket.StatusNormalClosure, "")
	ctx := context.Background()
	for {
		select {
		case <-disconnect:
			if session == 1 {
				_ = conn.Close(websocket.StatusGoingAway, "bye")
				return
			}
		default:
		}
		ctxRead, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
		_, data, err := conn.Read(ctxRead)
		cancel()
		if err != nil {
			if session == 1 && strings.Contains(err.Error(), "closed") {
				return
			}
			continue
		}
		var msg map[string]any
		if err := json.Unmarshal(data, &msg); err != nil {
			continue
		}
		switch msg["action"] {
		case "heartbeat":
		case "subscribe":
			params, _ := msg["params"].(map[string]any)
			syms, _ := params["symbols"].(string)
			mu.Lock()
			for _, s := range strings.Split(syms, ",") {
				if s != "" {
					active[s] = struct{}{}
				}
			}
			mu.Unlock()
		case "unsubscribe":
			params, _ := msg["params"].(map[string]any)
			syms, _ := params["symbols"].(string)
			mu.Lock()
			for _, s := range strings.Split(syms, ",") {
				delete(active, s)
			}
			mu.Unlock()
		}
	}
}
