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
	"sync/atomic"
	"time"

	"github.com/carpick/hackathon-2026-12-12/app/indicators"
	"golang.org/x/sync/singleflight"
)

const (
	defaultBaseURL       = "https://api.twelvedata.com"
	defaultCreditLimit   = 610
	defaultMaxRateRetry  = 5
	rateRetryBackoffBase = 200 * time.Millisecond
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
	cacheGet     func(ctx context.Context, key string) ([]byte, bool, error)
	cachePut     func(ctx context.Context, key string, payload []byte, fetchedAt time.Time) error
	clk          Clock
	creditLimit  int
	newsPath     string
	newsDisabled atomic.Bool

	mem *memCache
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
		mem:         newMemCache(),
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
	if lastClosed != "" {
		params.Set("end_date", dailyEndDate(lastClosed))
	}

	// "v2": entries cached before the end_date fix lack the lastClosed bar.
	key := cacheKey("time_series", symbol, "1day", lastClosed, outputsize) + "|v2"
	raw, err := c.getCached(ctx, key, func() ([]byte, error) {
		return c.doRequest(ctx, "/time_series", params, 1)
	})
	if err != nil {
		return nil, err
	}
	return parseTimeSeries(raw, lastClosed)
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

// getCachedEphemeral is in-memory only (used for news polling buckets).
func (c *Client) getCachedEphemeral(ctx context.Context, key string, fetch func() ([]byte, error)) ([]byte, error) {
	if v, ok := c.mem.Load(key, c.clk.Now()); ok {
		return v, nil
	}
	v, err, _ := c.sf.Do(key, func() (any, error) {
		if b, ok := c.mem.Load(key, c.clk.Now()); ok {
			return b, nil
		}
		b, err := fetch()
		if err != nil {
			return nil, err
		}
		if errorJSON(b) {
			if dailyQuotaJSON(b) || perMinuteRateLimitJSON(b) {
				return nil, twelvedataAPIError(b)
			}
			return nil, twelvedataAPIError(b)
		}
		c.mem.Store(key, b, c.clk.Now().Add(ephemeralTTL))
		return b, nil
	})
	if err != nil {
		return nil, err
	}
	return v.([]byte), nil
}

func (c *Client) getCached(ctx context.Context, key string, fetch func() ([]byte, error)) ([]byte, error) {
	if v, ok := c.mem.Load(key, c.clk.Now()); ok {
		return v, nil
	}
	if c.cacheGet != nil {
		if b, ok, err := c.cacheGet(ctx, key); err == nil && ok {
			if !errorJSON(b) {
				c.mem.Store(key, b, c.clk.Now().Add(memoryTTL))
				return b, nil
			}
		}
	}
	v, err, _ := c.sf.Do(key, func() (any, error) {
		if b, ok := c.mem.Load(key, c.clk.Now()); ok {
			return b, nil
		}
		b, err := fetch()
		if err != nil {
			return nil, err
		}
		if errorJSON(b) {
			return nil, twelvedataAPIError(b)
		}
		c.mem.Store(key, b, c.clk.Now().Add(memoryTTL))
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
	// Every endpoint authenticates with apikey; callers (news, fundamentals) may omit it.
	if params.Get("apikey") == "" && c.apiKey != "" {
		params.Set("apikey", c.apiKey)
	}
	var rateRetries int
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
			return nil, RedactSecret(err, c.apiKey)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == http.StatusTooManyRequests {
			if err := c.retryRateLimit(ctx, &rateRetries); err != nil {
				return nil, err
			}
			continue
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("twelvedata http %d: %s", resp.StatusCode, truncate(string(body), 200))
		}
		if dailyQuotaJSON(body) {
			return nil, twelvedataAPIError(body)
		}
		if perMinuteRateLimitJSON(body) {
			if err := c.retryRateLimit(ctx, &rateRetries); err != nil {
				return nil, err
			}
			continue
		}
		if errorJSON(body) {
			return nil, twelvedataAPIError(body)
		}
		return body, nil
	}
}

func (c *Client) retryRateLimit(ctx context.Context, rateRetries *int) error {
	*rateRetries++
	if *rateRetries > defaultMaxRateRetry {
		return errors.New("twelvedata per-minute rate limit retries exhausted")
	}
	backoff := rateRetryBackoffBase * time.Duration(*rateRetries)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(backoff):
	}
	return c.credits.WaitNextUTCMinute(ctx)
}

type apiError struct {
	Code    int
	Message string
}

func (e *apiError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("twelvedata error code %d: %s", e.Code, e.Message)
	}
	return fmt.Sprintf("twelvedata error code %d", e.Code)
}

func twelvedataAPIError(body []byte) error {
	var m struct {
		Status  string `json:"status"`
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(body, &m); err != nil {
		return fmt.Errorf("twelvedata error: %s", truncate(string(body), 200))
	}
	return &apiError{Code: m.Code, Message: m.Message}
}

func errorJSON(body []byte) bool {
	var m struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(body, &m); err != nil {
		return false
	}
	return m.Status == "error"
}

func dailyQuotaJSON(body []byte) bool {
	var m struct {
		Status  string `json:"status"`
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(body, &m); err != nil {
		return false
	}
	if m.Status != "error" {
		return false
	}
	msg := strings.ToLower(m.Message)
	if strings.Contains(msg, "run out") && strings.Contains(msg, "day") {
		return true
	}
	if strings.Contains(msg, "daily") && strings.Contains(msg, "credit") {
		return true
	}
	return false
}

func perMinuteRateLimitJSON(body []byte) bool {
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
	if m.Status != "error" {
		return false
	}
	msg := strings.ToLower(m.Message)
	if strings.Contains(msg, "per minute") || strings.Contains(msg, "per-minute") {
		return true
	}
	return strings.Contains(msg, "rate limit") || strings.Contains(msg, "too many requests")
}

func parseTimeSeries(raw []byte, lastClosed string) ([]indicators.Candle, error) {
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
		if lastClosed != "" && c.Datetime > lastClosed {
			continue
		}
		out = append(out, c)
	}
	return out, nil
}

// dailyEndDate makes end_date cover the whole lastClosed day. Twelve Data
// treats a date-only end_date as exclusive for US equities (end_date=2026-12-11
// returns bars up to 2026-12-10), which shifted every stock backtest window one
// session into the past. Bars after lastClosed are still dropped by
// parseTimeSeries.
func dailyEndDate(lastClosed string) string {
	return lastClosed + " 23:59:59"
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

func (c *creditCounter) Wait(ctx context.Context, need int) error {
	for {
		c.mu.Lock()
		c.align()
		if c.used+need <= c.limit {
			c.used += need
			c.mu.Unlock()
			return nil
		}
		waitUntil := time.Unix((c.window+1)*60, 0).UTC()
		c.mu.Unlock()
		if err := sleepUntil(ctx, c.clk, waitUntil, 50*time.Millisecond); err != nil {
			return err
		}
	}
}

func (c *creditCounter) WaitNextUTCMinute(ctx context.Context) error {
	now := c.clk.Now().UTC()
	waitUntil := now.Truncate(time.Minute).Add(time.Minute)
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
