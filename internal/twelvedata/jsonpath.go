package twelvedata

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// ParseFieldRef splits "endpoint.rest.of.path" into API path "/endpoint" and JSON segments.
func ParseFieldRef(field string) (endpoint string, segments []string, ok bool) {
	field = strings.TrimSpace(field)
	if field == "" {
		return "", nil, false
	}
	parts := strings.Split(field, ".")
	if len(parts) < 2 {
		return "", nil, false
	}
	return "/" + parts[0], parts[1:], true
}

// ResolveNumeric walks unmarshaled JSON using path segments (numeric = array index).
func ResolveNumeric(raw []byte, segments []string) (float64, bool) {
	if len(segments) == 0 {
		return 0, false
	}
	var root any
	if err := json.Unmarshal(raw, &root); err != nil {
		return 0, false
	}
	v, ok := walkAny(root, segments)
	if !ok {
		return 0, false
	}
	return floatFromAny(v)
}

func walkAny(cur any, segments []string) (any, bool) {
	if len(segments) == 0 {
		return cur, true
	}
	key := segments[0]
	rest := segments[1:]
	switch node := cur.(type) {
	case map[string]any:
		child, ok := node[key]
		if !ok {
			return nil, false
		}
		return walkAny(child, rest)
	case []any:
		idx, err := strconv.Atoi(key)
		if err != nil || idx < 0 || idx >= len(node) {
			return nil, false
		}
		return walkAny(node[idx], rest)
	default:
		return nil, false
	}
}

func floatFromAny(v any) (float64, bool) {
	switch x := v.(type) {
	case nil:
		return 0, false
	case float64:
		if !isFinite(x) {
			return 0, false
		}
		return x, true
	case json.Number:
		f, err := x.Float64()
		if err != nil || !isFinite(f) {
			return 0, false
		}
		return f, true
	case string:
		s := strings.TrimSpace(x)
		if s == "" || strings.EqualFold(s, "null") || strings.EqualFold(s, "n/a") {
			return 0, false
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || !isFinite(f) {
			return 0, false
		}
		return f, true
	default:
		return 0, false
	}
}

func isFinite(f float64) bool {
	return !math.IsNaN(f) && !math.IsInf(f, 0)
}

// PayloadIsAPIError reports Twelve Data error envelopes that should not be cached as data.
func PayloadIsAPIError(raw []byte) bool {
	var m struct {
		Status  string `json:"status"`
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return false
	}
	if m.Status != "error" {
		return false
	}
	// Missing fundamental for symbol (ETF) — treat as undefined, not a hard failure.
	return true
}
