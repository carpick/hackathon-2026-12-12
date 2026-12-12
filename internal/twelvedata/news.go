package twelvedata

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Article is a normalized news item.
type Article struct {
	Key         string
	ID          string
	URL         string
	Title       string
	Summary     string
	PublishedAt time.Time
}

// NewsFetcher loads symbol news.
type NewsFetcher interface {
	FetchNews(ctx context.Context, symbol string) ([]Article, error)
}

// NewsPath sets the HTTP path for news (default "/news").
func NewsPath(path string) Option {
	return func(cl *Client) {
		if strings.TrimSpace(path) != "" {
			cl.newsPath = path
		}
	}
}

func (c *Client) newsEndpoint() string {
	if c.newsPath != "" {
		return c.newsPath
	}
	return "/news"
}

// FetchNews retrieves and normalizes articles for a symbol.
func (c *Client) FetchNews(ctx context.Context, symbol string) ([]Article, error) {
	params := url.Values{}
	params.Set("symbol", symbol)
	if c.newsDisabled.Load() {
		return nil, nil
	}
	key := newsCacheKey(symbol, c.clk.Now())
	raw, err := c.getCachedEphemeral(ctx, key, func() ([]byte, error) {
		return c.doRequest(ctx, c.newsEndpoint(), params, 1)
	})
	if err != nil {
		if strings.Contains(err.Error(), "http 404") {
			c.newsDisabled.Store(true)
			return nil, nil
		}
		return nil, err
	}
	if PayloadIsAPIError(raw) {
		return nil, nil
	}
	return ParseNewsArticles(raw)
}

func newsCacheKey(symbol string, now time.Time) string {
	bucket := now.UTC().Unix() / 60
	return strings.Join([]string{"news", symbol, strconv.FormatInt(bucket, 10), "", "0"}, "|")
}

// ParseNewsArticles accepts common Twelve Data / partner news JSON shapes.
func ParseNewsArticles(raw []byte) ([]Article, error) {
	var root any
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, err
	}
	items := extractNewsArray(root)
	out := make([]Article, 0, len(items))
	for _, it := range items {
		a, ok := mapArticle(it)
		if ok {
			out = append(out, a)
		}
	}
	return out, nil
}

func extractNewsArray(root any) []map[string]any {
	switch node := root.(type) {
	case map[string]any:
		for _, key := range []string{"data", "news", "articles", "values"} {
			if v, ok := node[key]; ok {
				if arr, ok := v.([]any); ok {
					return mapsFromSlice(arr)
				}
			}
		}
	case []any:
		return mapsFromSlice(node)
	}
	return nil
}

func mapsFromSlice(arr []any) []map[string]any {
	out := make([]map[string]any, 0, len(arr))
	for _, el := range arr {
		if m, ok := el.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func mapArticle(m map[string]any) (Article, bool) {
	title := firstString(m, "title", "headline", "name")
	if title == "" {
		return Article{}, false
	}
	summary := firstString(m, "summary", "description", "text", "snippet")
	urlStr := firstString(m, "url", "link", "source_url")
	id := firstString(m, "id", "uuid", "article_id")
	if id == "" && urlStr != "" {
		id = urlStr
	}
	if id == "" {
		sum := sha256.Sum256([]byte(title + "|" + summary))
		id = hex.EncodeToString(sum[:8])
	}
	ts := firstTime(m, "published_at", "published_datetime", "datetime", "date", "time_published")
	if ts.IsZero() {
		return Article{}, false
	}
	key := id
	if urlStr != "" {
		key = urlStr
	}
	return Article{
		Key:         key,
		ID:          id,
		URL:         urlStr,
		Title:       title,
		Summary:     summary,
		PublishedAt: ts.UTC(),
	}, true
}

func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func firstTime(m map[string]any, keys ...string) time.Time {
	for _, k := range keys {
		v, ok := m[k]
		if !ok {
			continue
		}
		switch t := v.(type) {
		case string:
			s := strings.TrimSpace(t)
			if s == "" {
				continue
			}
			for _, layout := range []string{
				time.RFC3339,
				"2006-01-02T15:04:05",
				"2006-01-02 15:04:05",
				"2006-01-02",
			} {
				if parsed, err := time.Parse(layout, s); err == nil {
					return parsed.UTC()
				}
			}
		case float64:
			// Unix seconds
			return time.Unix(int64(t), 0).UTC()
		}
	}
	return time.Time{}
}

// NewsDisabled reports whether news fetches are unavailable on this client.
func (c *Client) NewsDisabled() bool {
	return c.newsDisabled.Load()
}

// WrapHTTPStatus helps tests detect 404 without parsing bodies.
func HTTPStatus(err error) int {
	if err == nil {
		return http.StatusOK
	}
	msg := err.Error()
	if strings.Contains(msg, "http 404") {
		return http.StatusNotFound
	}
	return 0
}
