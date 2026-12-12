package twelvedata

import (
	"context"
	"net/url"
)

// ResolveField fetches a fundamental endpoint and resolves a numeric field path.
// Missing paths and API error payloads yield ok=false without error.
func (c *Client) ResolveField(ctx context.Context, symbol, fieldRef string) (float64, bool, error) {
	endpoint, segments, ok := ParseFieldRef(fieldRef)
	if !ok {
		return 0, false, nil
	}
	params := url.Values{}
	params.Set("symbol", symbol)
	raw, err := c.FetchJSON(ctx, endpoint, params)
	if err != nil {
		return 0, false, err
	}
	if PayloadIsAPIError(raw) {
		return 0, false, nil
	}
	v, ok := ResolveNumeric(raw, segments)
	return v, ok, nil
}
