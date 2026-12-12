package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/carpick/hackathon-2026-12-12/app/stream"
	"github.com/carpick/hackathon-2026-12-12/internal/twelvedata"
	"github.com/coder/websocket"
)

const (
	wsURLFmt         = "wss://ws.twelvedata.com/v1/quotes/price?apikey=%s"
	heartbeatEvery   = 10 * time.Second
	debounceDuration = 200 * time.Millisecond
)

// Worker connects to Twelve Data and feeds ticks into the stream service.
type Worker struct {
	log    *slog.Logger
	apiKey string
	stream *stream.Service

	dialContext func(ctx context.Context, u string) (*websocket.Conn, error)

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu         sync.Mutex
	wantSubs   map[string]struct{}
	debounce   *time.Timer
	activeSubs map[string]struct{}
	subTrigger chan struct{}
}

func New(log *slog.Logger, apiKey string, svc *stream.Service) *Worker {
	ctx, cancel := context.WithCancel(context.Background())
	w := &Worker{
		log:         log,
		apiKey:      apiKey,
		stream:      svc,
		dialContext: defaultDial,
		ctx:         ctx,
		cancel:      cancel,
		wantSubs:    make(map[string]struct{}),
		activeSubs:  make(map[string]struct{}),
		subTrigger:  make(chan struct{}, 1),
	}
	svc.OnIndexChange(w.setWantSymbols)
	return w
}

func (w *Worker) SetDial(fn func(ctx context.Context, u string) (*websocket.Conn, error)) {
	w.dialContext = fn
}

func defaultDial(ctx context.Context, u string) (*websocket.Conn, error) {
	conn, _, err := websocket.Dial(ctx, u, nil)
	return conn, err
}

func (w *Worker) Start() {
	if strings.TrimSpace(w.apiKey) == "" {
		w.log.Warn("TWELVEDATA_API_KEY is empty; WebSocket worker will stay idle")
		return
	}
	w.wg.Add(1)
	go w.run()
}

func (w *Worker) Stop() {
	w.cancel()
	w.wg.Wait()
}

func (w *Worker) setWantSymbols(symbols map[string]struct{}) {
	w.mu.Lock()
	w.wantSubs = symbols
	if w.debounce != nil {
		w.debounce.Stop()
	}
	w.debounce = time.AfterFunc(debounceDuration, func() {
		select {
		case w.subTrigger <- struct{}{}:
		default:
		}
	})
	w.mu.Unlock()
}

func (w *Worker) run() {
	defer w.wg.Done()
	backoff := time.Second
	for {
		select {
		case <-w.ctx.Done():
			return
		default:
		}
		err := w.session(&backoff)
		if w.ctx.Err() != nil {
			return
		}
		w.log.Warn("websocket disconnected", "err", twelvedata.RedactSecret(err, w.apiKey))
		jitter := time.Duration(rand.Int63n(int64(backoff / 2)))
		sleep := backoff + jitter
		select {
		case <-time.After(sleep):
		case <-w.ctx.Done():
			return
		}
		if backoff < 15*time.Second {
			backoff *= 2
		}
	}
}

func (w *Worker) session(backoff *time.Duration) error {
	u := fmt.Sprintf(wsURLFmt, url.QueryEscape(w.apiKey))
	conn, err := w.dialContext(w.ctx, u)
	if err != nil {
		return err
	}
	defer conn.Close(websocket.StatusNormalClosure, "shutdown")

	w.mu.Lock()
	w.activeSubs = make(map[string]struct{})
	w.mu.Unlock()

	if err := w.applySubscriptions(conn); err != nil {
		return err
	}
	*backoff = time.Second

	hbCtx, hbCancel := context.WithCancel(w.ctx)
	defer hbCancel()
	go w.heartbeat(hbCtx, conn)

	readErr := make(chan error, 1)
	go func() {
		for {
			_, data, err := conn.Read(w.ctx)
			if err != nil {
				readErr <- err
				return
			}
			recv := time.Now()
			var msg map[string]any
			if err := json.Unmarshal(data, &msg); err != nil {
				continue
			}
			event, _ := msg["event"].(string)
			if event != "price" {
				continue
			}
			symbol, _ := msg["symbol"].(string)
			price, ok := floatField(msg["price"])
			if symbol == "" || !ok {
				continue
			}
			if strings.HasPrefix(symbol, "EVAL:") {
				continue
			}
			ts, err := parseWSTimestamp(msg["timestamp"])
			if err != nil {
				continue
			}
			ts = refineFeedTimestamp(ts, recv)
			w.stream.ProcessLiveTick(stream.Tick{Symbol: symbol, Price: price, Timestamp: ts})
		}
	}()

	for {
		select {
		case <-w.ctx.Done():
			return w.ctx.Err()
		case <-w.subTrigger:
			if err := w.applySubscriptions(conn); err != nil {
				return err
			}
		case err := <-readErr:
			return err
		}
	}
}

func (w *Worker) heartbeat(ctx context.Context, conn *websocket.Conn) {
	t := time.NewTicker(heartbeatEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			payload := []byte(`{"action":"heartbeat"}`)
			if err := conn.Write(ctx, websocket.MessageText, payload); err != nil {
				return
			}
		}
	}
}

func (w *Worker) applySubscriptions(conn *websocket.Conn) error {
	w.mu.Lock()
	want := make(map[string]struct{}, len(w.wantSubs))
	for s := range w.wantSubs {
		want[s] = struct{}{}
	}
	var toSub, toUnsub []string
	for s := range want {
		if _, ok := w.activeSubs[s]; !ok {
			toSub = append(toSub, s)
		}
	}
	for s := range w.activeSubs {
		if _, ok := want[s]; !ok {
			toUnsub = append(toUnsub, s)
		}
	}
	w.mu.Unlock()

	if len(toSub) > 0 {
		if err := w.sendAction(conn, "subscribe", toSub); err != nil {
			return err
		}
		w.mu.Lock()
		for _, s := range toSub {
			w.activeSubs[s] = struct{}{}
		}
		w.mu.Unlock()
	}
	if len(toUnsub) > 0 {
		if err := w.sendAction(conn, "unsubscribe", toUnsub); err != nil {
			return err
		}
		w.mu.Lock()
		for _, s := range toUnsub {
			delete(w.activeSubs, s)
		}
		w.mu.Unlock()
	}
	return nil
}

func (w *Worker) sendAction(conn *websocket.Conn, action string, symbols []string) error {
	payload, err := json.Marshal(map[string]any{
		"action": action,
		"params": map[string]string{"symbols": strings.Join(symbols, ",")},
	})
	if err != nil {
		return err
	}
	return conn.Write(w.ctx, websocket.MessageText, payload)
}

func floatField(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case string:
		var f float64
		_, err := fmt.Sscanf(n, "%f", &f)
		return f, err == nil
	default:
		return 0, false
	}
}
