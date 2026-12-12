package server_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/carpick/hackathon-2026-12-12/internal/testutil"
)

func doReq(t *testing.T, method, url string, body io.Reader, hdr map[string]string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func TestOversizedBodiesRejected(t *testing.T) {
	h := testutil.NewHarness(t)
	huge := `{"name":"` + strings.Repeat("x", 2<<20) + `"}`
	resp := doReq(t, http.MethodPost, h.Server.URL+"/users/u/rules", strings.NewReader(huge),
		map[string]string{"Content-Type": "application/json"})
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("rules: status %d want 413", resp.StatusCode)
	}

	ticks := `{"ticks":[` + strings.Repeat(`{"symbol":"EVAL:A","price":1,"timestamp":"2026-12-12T15:00:00.000Z"},`, 300000) + `]}`
	resp = doReq(t, http.MethodPost, h.Server.URL+"/eval/ticks", strings.NewReader(ticks), map[string]string{
		"Content-Type": "application/json", "Authorization": "Bearer " + h.EvalTok,
	})
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("ticks: status %d want 413", resp.StatusCode)
	}
}

func TestBacktestDaysUpperBound(t *testing.T) {
	h := testutil.NewHarness(t)
	body := `{"name":"p","symbols":["AAPL"],"condition":{"left":{"price":{}},"op":"gt","right":{"value":1}}}`
	resp := doReq(t, http.MethodPost, h.Server.URL+"/users/u/rules", bytes.NewReader([]byte(body)),
		map[string]string{"Content-Type": "application/json"})
	var out struct {
		RuleID string `json:"rule_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || out.RuleID == "" {
		t.Fatalf("create rule: %d", resp.StatusCode)
	}
	resp = doReq(t, http.MethodGet, h.Server.URL+"/users/u/rules/"+out.RuleID+"/backtest?days=100000", nil, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status %d want 400", resp.StatusCode)
	}
}

func TestDeleteRuleClearsPerRuleState(t *testing.T) {
	h := testutil.NewHarness(t)
	body := `{"name":"p","symbols":["EVAL:DEL"],"condition":{"left":{"price":{}},"op":"gt","right":{"value":0}}}`
	resp := doReq(t, http.MethodPost, h.Server.URL+"/users/u/rules", strings.NewReader(body),
		map[string]string{"Content-Type": "application/json"})
	var out struct {
		RuleID string `json:"rule_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if _, err := h.DB.Writer.Exec(`INSERT INTO seen_news (rule_id, symbol, news_key, published_at, seen_at) VALUES (?, 'EVAL:DEL', 'k', 'x', 'x')`, out.RuleID); err != nil {
		t.Fatal(err)
	}
	resp = doReq(t, http.MethodDelete, h.Server.URL+"/users/u/rules/"+out.RuleID, nil, nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete status %d", resp.StatusCode)
	}
	var n int
	if err := h.DB.Reader.QueryRow(`SELECT COUNT(*) FROM seen_news WHERE rule_id = ?`, out.RuleID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("seen_news rows %d want 0", n)
	}
}
