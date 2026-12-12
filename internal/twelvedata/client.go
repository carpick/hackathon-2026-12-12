package twelvedata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/carpick/hackathon-2026-12-12/app/indicators"
	"golang.org/x/sync/singleflight"
)

const (
	defaultBaseURL     = "https://api.twelvedata.com"
	defaultCreditLimit = 610
)

// MarketClient fetches daily OHLCV series (and generic JSON for future fundamentals).
type MarketClient interface {
	DailySeries(ctx context.Context, symbol string, outputsize int, lastClosed string) ([]indicators.Candle, error)
	FetchJSON(ctx context.Context, endpoint string, params url.Values) ([]byte, error)
	ResolveField(ctx context.Context, symbol, fieldRef string) (float64, bool, error)
	FetchNews(ctx context.Context, symbol string) ([]Article, error)
}

// Clock provides time for credit windows and cache keys.
type Clock interface {
	Now() time.Time
}

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now().UTC() }

// Client is the production Twelve Data HTTP client.
type Client struct {
	apiKey       string
	baseURL      string
	http         *http.Client
	credits      *creditCounter
	sf           singleflight.Group
	mem          sync.Map // cacheKey -> []byte
	cacheGet     func(ctx context.Context, key string) ([]byte, bool, error)
	cachePut     func(ctx context.Context, key string, payload []byte, fetchedAt time.Time) error
	clk          Clock
	creditLimit  int
	newsPath     string
	newsDisabled bool
}

type Option func(*Client)

func WithClock(c Clock) Option {
	return func(cl *Client) { cl.clk = c }
}

func WithCache(
	get func(context.Context, string) ([]byte, bool, error),
	put func(context.Context, string, []byte, time.Time) error,
) Option {
	return func(cl *Client) {
		cl.cacheGet = get
		cl.cachePut = put
	}
}

func WithCreditLimit(n int) Option {
	return func(cl *Client) { cl.creditLimit = n }
}

func WithBaseURL(u string) Option {
	return func(cl *Client) { cl.baseURL = u }
}

func NewClient(apiKey string, opts ...Option) *Client {
	cl := &Client{
		apiKey:  apiKey,
		baseURL: defaultBaseURL,
		http: &http.Client{
			Timeout: 30 * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:        32,
				MaxIdleConnsPerHost: 16,
				IdleConnTimeout:     90 * time.Second,
			},
		},
		clk:         systemClock{},
		creditLimit: defaultCreditLimit,
	}
	for _, o := range opts {
		o(cl)
	}
	cl.credits = newCreditCounter(cl.clk, cl.creditLimit)
	return cl
}

func (c *Client) DailySeries(ctx context.Context, symbol string, outputsize int, lastClosed string) ([]indicators.Candle, error) {
	if outputsize <= 0 {
		return nil, fmt.Errorf("outputsize must be positive")
	}
	params := url.Values{}
	params.Set("symbol", symbol)
	params.Set("interval", "1day")
	params.Set("outputsize", strconv.Itoa(outputsize))
	params.Set("apikey", c.apiKey)

	key := cacheKey("time_series", symbol, "1day", lastClosed, outputsize)
	raw, err := c.getCached(ctx, key, func() ([]byte, error) {
		return c.doRequest(ctx, "/time_series", params, 1)
	})
	if err != nil {
		return nil, err
	}
	return parseTimeSeries(raw)
}

func (c *Client) FetchJSON(ctx context.Context, endpoint string, params url.Values) ([]byte, error) {
	if params == nil {
		params = url.Values{}
	}
	cp := url.Values{}
	for k, vs := range params {
		for _, v := range vs {
			cp.Add(k, v)
		}
	}
	cp.Set("apikey", c.apiKey)
	symbol := cp.Get("symbol")
	lastClosed := cp.Get("_last_closed")
	outputsize := cp.Get("outputsize")
	key := cacheKey(endpoint, symbol, cp.Get("interval"), lastClosed, atoiDefault(outputsize, 0))
	return c.getCached(ctx, key, func() ([]byte, error) {
		return c.doRequest(ctx, endpoint, cp, 1)
	})
}

func (c *Client) getCached(ctx context.Context, key string, fetch func() ([]byte, error)) ([]byte, error) {
	if v, ok := c.mem.Load(key); ok {
		return v.([]byte), nil
	}
	if c.cacheGet != nil {
		if b, ok, err := c.cacheGet(ctx, key); err == nil && ok {
			c.mem.Store(key, b)
			return b, nil
		}
	}
	v, err, _ := c.sf.Do(key, func() (any, error) {
		if b, ok := c.mem.Load(key); ok {
			return b.([]byte), nil
		}
		b, err := fetch()
		if err != nil {
			return nil, err
		}
		c.mem.Store(key, b)
		if c.cachePut != nil {
			_ = c.cachePut(ctx, key, b, c.clk.Now())
		}
		return b, nil
	})
	if err != nil {
		return nil, err
	}
	return v.([]byte), nil
}

func (c *Client) doRequest(ctx context.Context, path string, params url.Values, credits int) ([]byte, error) {
	params.Del("_last_closed")
	for {
		if err := c.credits.Wait(ctx, credits); err != nil {
			return nil, err
		}
		u := c.baseURL + path + "?" + params.Encode()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		resp, err := c.http.Do(req)
		if err != nil {
			return nil, err
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == http.StatusTooManyRequests {
			if err := c.credits.WaitNextUTCMinute(ctx); err != nil {
				return nil, err
			}
			continue
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("twelvedata http %d: %s", resp.StatusCode, truncate(string(body), 200))
		}
		if rateLimitedJSON(body) {
			if err := c.credits.WaitNextUTCMinute(ctx); err != nil {
				return nil, err
			}
			continue
		}
		c.credits.Spend(credits)
		return body, nil
	}
}

func rateLimitedJSON(body []byte) bool {
	var m struct {
		Status  string `json:"status"`
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(body, &m); err != nil {
		return false
	}
	if m.Code == 429 {
		return true
	}
	if m.Status == "error" && (m.Code == 429 || strings.Contains(strings.ToLower(m.Message), "rate") || strings.Contains(strings.ToLower(m.Message), "credit")) {
		return true
	}
	return false
}

func parseTimeSeries(raw []byte) ([]indicators.Candle, error) {
	var m struct {
		Status string              `json:"status"`
		Code   int                 `json:"code"`
		Values []map[string]string `json:"values"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	if m.Status == "error" {
		return nil, fmt.Errorf("twelvedata error code %d", m.Code)
	}
	// API returns newest-first; normalize oldest-first.
	out := make([]indicators.Candle, 0, len(m.Values))
	for i := len(m.Values) - 1; i >= 0; i-- {
		c, err := indicators.ParseTwelveDataBar(m.Values[i])
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

func cacheKey(endpoint, symbol, interval, lastClosed string, outputsize int) string {
	return strings.Join([]string{endpoint, symbol, interval, lastClosed, strconv.Itoa(outputsize)}, "|")
}

func atoiDefault(s string, def int) int {
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// creditCounter tracks spend per UTC minute window.
type creditCounter struct {
	mu     sync.Mutex
	clk    Clock
	limit  int
	window int64
	used   int
}

func newCreditCounter(clk Clock, limit int) *creditCounter {
	return &creditCounter{clk: clk, limit: limit}
}

func (c *creditCounter) Spend(n int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.align()
	c.used += n
}

func (c *creditCounter) Wait(ctx context.Context, need int) error {
	for {
		c.mu.Lock()
		c.align()
		if c.used+need <= c.limit {
			c.mu.Unlock()
			return nil
		}
		waitUntil := time.Unix(c.window+60, 0).UTC()
		c.mu.Unlock()
		if err := sleepUntil(ctx, c.clk, waitUntil, 50*time.Millisecond); err != nil {
			return err
		}
	}
}

func (c *creditCounter) WaitNextUTCMinute(ctx context.Context) error {
	c.mu.Lock()
	c.align()
	waitUntil := time.Unix(c.window+60, 0).UTC()
	c.mu.Unlock()
	jitter := time.Duration(rand.Intn(200)) * time.Millisecond
	waitUntil = waitUntil.Add(jitter)
	return sleepUntil(ctx, c.clk, waitUntil, 50*time.Millisecond)
}

func (c *creditCounter) align() {
	now := c.clk.Now().UTC()
	w := now.Unix() / 60
	if w != c.window {
		c.window = w
		c.used = 0
	}
}

func sleepUntil(ctx context.Context, clk Clock, until time.Time, poll time.Duration) error {
	for {
		if d := until.Sub(clk.Now()); d <= 0 {
			return nil
		} else if d < poll {
			poll = d
		}
		t := time.NewTimer(poll)
		select {
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		case <-t.C:
			t.Stop()
		}
	}
}

var ErrNoAPIKey = errors.New("twelvedata api key not configured")
