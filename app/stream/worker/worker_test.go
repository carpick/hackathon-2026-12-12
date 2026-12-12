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

func TestWorkerSubscribeOnQuietConnection(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	dbPath := filepath.Join(t.TempDir(), "quiet.db")
	db, err := storage.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	svc := stream.NewService(log, streamrepo.New(db.Writer, db.Reader), alertrepo.New(db.Writer, db.Reader), rulerepo.New(db.Writer, db.Reader))
	if err := svc.Bootstrap(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	var mu sync.Mutex
	saw := make(map[string]struct{})
	ready := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		close(ready)
		go func() {
			ctx := context.Background()
			for {
				_, data, err := conn.Read(ctx)
				if err != nil {
					return
				}
				var msg map[string]any
				if json.Unmarshal(data, &msg) != nil {
					continue
				}
				if msg["action"] != "subscribe" {
					continue
				}
				params, _ := msg["params"].(map[string]any)
				syms, _ := params["symbols"].(string)
				mu.Lock()
				for _, s := range strings.Split(syms, ",") {
					if s != "" {
						saw[s] = struct{}{}
					}
				}
				mu.Unlock()
			}
		}()
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	w := worker.New(log, "test-key", svc)
	w.SetDial(func(ctx context.Context, _ string) (*websocket.Conn, error) {
		c, _, err := websocket.Dial(ctx, wsURL, nil)
		return c, err
	})
	w.Start()
	defer w.Stop()

	select {
	case <-ready:
	case <-time.After(3 * time.Second):
		t.Fatal("server not ready")
	}

	if err := svc.OnRuleCreated(context.Background(), rulerepo.Rule{
		RuleID: "r1", UserID: "u", Mode: "stream", Symbols: []string{"EUR/USD"},
		Condition: json.RawMessage(`{"left":{"price":{}},"op":"gt","right":{"value":0}}`),
	}); err != nil {
		t.Fatal(err)
	}

	deadline := time.After(500 * time.Millisecond)
	for {
		mu.Lock()
		_, ok := saw["EUR/USD"]
		mu.Unlock()
		if ok {
			return
		}
		select {
		case <-deadline:
			t.Fatal("subscribe not sent on quiet connection within debounce window")
		case <-time.After(20 * time.Millisecond):
		}
	}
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
