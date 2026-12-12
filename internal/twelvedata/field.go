package twelvedata

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
)

// Marker cached when a symbol has no fundamentals for an endpoint (ETF, missing path).
var fundamentalMissMarker = []byte(`{"_fundamental_miss":true}`)

// ResolveField fetches a fundamental endpoint and resolves a numeric field path.
// Missing paths and unavailable endpoints yield ok=false without error.
func (c *Client) ResolveField(ctx context.Context, symbol, fieldRef string) (float64, bool, error) {
	endpoint, segments, ok := ParseFieldRef(fieldRef)
	if !ok {
		return 0, false, nil
	}
	day := c.clk.Now().UTC().Format("2006-01-02")
	key := cacheKey(endpoint, symbol, "fund", day, 0)
	raw, err := c.fetchFundamentalPayload(ctx, key, endpoint, symbol)
	if err != nil {
		if isFundamentalUnavailableErr(err) {
			return 0, false, nil
		}
		return 0, false, err
	}
	if len(raw) == 0 || bytes.Equal(raw, fundamentalMissMarker) {
		return 0, false, nil
	}
	v, ok := ResolveNumeric(raw, segments)
	return v, ok, nil
}

func (c *Client) fetchFundamentalPayload(ctx context.Context, key, endpoint, symbol string) ([]byte, error) {
	if v, ok := c.mem.Load(key, c.clk.Now()); ok {
		return v, nil
	}
	if c.cacheGet != nil {
		if b, ok, err := c.cacheGet(ctx, key); err == nil && ok {
			c.mem.Store(key, b, c.clk.Now().Add(memoryTTL))
			return b, nil
		}
	}
	v, err, _ := c.sf.Do(key, func() (any, error) {
		if b, ok := c.mem.Load(key, c.clk.Now()); ok {
			return b, nil
		}
		params := url.Values{}
		params.Set("symbol", symbol)
		body, err := c.doRequest(ctx, endpoint, params, 1)
		if err != nil {
			if isHTTPNotFound(err) || isFundamentalUnavailableErr(err) {
				c.storeFundamentalMiss(ctx, key)
				return fundamentalMissMarker, nil
			}
			return nil, err
		}
		if errorJSON(body) {
			if fundamentalUnavailableJSON(body) {
				c.storeFundamentalMiss(ctx, key)
				return fundamentalMissMarker, nil
			}
			return nil, twelvedataAPIError(body)
		}
		c.mem.Store(key, body, c.clk.Now().Add(memoryTTL))
		if c.cachePut != nil {
			_ = c.cachePut(ctx, key, body, c.clk.Now())
		}
		return body, nil
	})
	if err != nil {
		return nil, err
	}
	return v.([]byte), nil
}

func (c *Client) storeFundamentalMiss(ctx context.Context, key string) {
	c.mem.Store(key, fundamentalMissMarker, c.clk.Now().Add(memoryTTL))
	if c.cachePut != nil {
		_ = c.cachePut(ctx, key, fundamentalMissMarker, c.clk.Now())
	}
}

func isHTTPNotFound(err error) bool {
	return err != nil && strings.Contains(err.Error(), "http 404")
}

func isFundamentalUnavailableErr(err error) bool {
	if err == nil {
		return false
	}
	var api *apiError
	if errors.As(err, &api) {
		return api.Code == 404 || api.Code == 400
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "not found") || strings.Contains(msg, "not available")
}

func fundamentalUnavailableJSON(body []byte) bool {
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
	if m.Code == 404 {
		return true
	}
	msg := strings.ToLower(m.Message)
	return strings.Contains(msg, "not found") || strings.Contains(msg, "not available") || strings.Contains(msg, "no data")
}
