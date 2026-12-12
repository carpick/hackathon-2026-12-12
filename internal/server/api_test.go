package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	alertrepo "github.com/carpick/hackathon-2026-12-12/app/alert/repository"
	"github.com/carpick/hackathon-2026-12-12/internal/ids"
	"github.com/carpick/hackathon-2026-12-12/internal/testutil"
	"github.com/carpick/hackathon-2026-12-12/internal/timefmt"
)

type validationCase struct {
	ID           string          `json:"id"`
	Description  string          `json:"description"`
	ExpectStatus int             `json:"expect_status"`
	Body         json.RawMessage `json:"body"`
	RawBody      string          `json:"raw_body"`
}

type publicCases struct {
	Validation []validationCase `json:"validation"`
}

func TestPublicValidationCases(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "evals", "public_cases.json"))
	if err != nil {
		t.Fatalf("read cases: %v", err)
	}
	var cases publicCases
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatalf("parse: %v", err)
	}
	h := testutil.NewHarness(t)
	for _, tc := range cases.Validation {
		tc := tc
		t.Run(tc.ID, func(t *testing.T) {
			var body io.Reader
			if tc.RawBody != "" {
				body = strings.NewReader(tc.RawBody)
			} else {
				body = bytes.NewReader(tc.Body)
			}
			req, _ := http.NewRequest(http.MethodPost, h.Server.URL+"/users/u1/rules", body)
			req.Header.Set("Content-Type", "application/json")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != tc.ExpectStatus {
				b, _ := io.ReadAll(resp.Body)
				t.Fatalf("status %d want %d body %s", resp.StatusCode, tc.ExpectStatus, b)
			}
			if tc.ExpectStatus == http.StatusBadRequest || tc.ExpectStatus == http.StatusUnauthorized {
				assertErrorJSON(t, resp)
			}
			if tc.ExpectStatus == http.StatusCreated {
				var out struct {
					RuleID string `json:"rule_id"`
				}
				if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || out.RuleID == "" {
					t.Fatalf("expected rule_id")
				}
			}
		})
	}
}

func TestValidationExtras(t *testing.T) {
	h := testutil.NewHarness(t)
	cases := []struct {
		name string
		body string
		want string
	}{
		{
			name: "unknown field",
			body: `{"name":"x","symbols":["EUR/USD"],"extra":1,"condition":{"left":{"price":{}},"op":"gt","right":{"value":1}}}`,
			want: "unknown",
		},
		{
			name: "multi key operand",
			body: `{"name":"x","symbols":["EUR/USD"],"condition":{"left":{"price":{},"value":1},"op":"gt","right":{"value":1}}}`,
			want: "exactly one key",
		},
		{
			name: "time_period zero",
			body: `{"name":"x","symbols":["EUR/USD"],"condition":{"left":{"indicator":{"name":"rsi","interval":"5min","time_period":0}},"op":"lt","right":{"value":1}}}`,
			want: "time_period",
		},
		{
			name: "mixed intervals",
			body: `{"name":"x","symbols":["EUR/USD"],"condition":{"all":[{"left":{"indicator":{"name":"rsi","interval":"1day","time_period":14}},"op":"lt","right":{"value":30}},{"left":{"indicator":{"name":"rsi","interval":"5min","time_period":14}},"op":"lt","right":{"value":30}}]}}`,
			want: "mix",
		},
		{
			name: "unknown stream indicator",
			body: `{"name":"x","symbols":["EUR/USD"],"condition":{"left":{"indicator":{"name":"stoch","interval":"5min","time_period":14}},"op":"lt","right":{"value":1}}}`,
			want: "not computed locally",
		},
		{
			name: "non-number value",
			body: `{"name":"x","symbols":["EUR/USD"],"condition":{"left":{"price":{}},"op":"gt","right":{"value":"oops"}}}`,
			want: "must be a number",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequest(http.MethodPost, h.Server.URL+"/users/u1/rules", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusBadRequest {
				b, _ := io.ReadAll(resp.Body)
				t.Fatalf("status %d body %s", resp.StatusCode, b)
			}
			var out struct {
				Error string `json:"error"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&out)
			if !strings.Contains(out.Error, tc.want) {
				t.Fatalf("error %q want substring %q", out.Error, tc.want)
			}
		})
	}
}

func TestCRUD_C01_CreateAndList(t *testing.T) {
	h := testutil.NewHarness(t)
	body := `{"name":"r1","symbols":["EUR/USD"],"condition":{"left":{"price":{}},"op":"gt","right":{"value":0}}}`
	ruleID := postRule(t, h, "alice", body)
	rules := getRules(t, h, "alice")
	if len(rules) != 1 || rules[0].RuleID != ruleID {
		t.Fatalf("rules %+v", rules)
	}
}

func TestCRUD_C02_Delete(t *testing.T) {
	h := testutil.NewHarness(t)
	body := `{"name":"r1","symbols":["EUR/USD"],"condition":{"left":{"price":{}},"op":"gt","right":{"value":0}}}`
	ruleID := postRule(t, h, "alice", body)
	deleteRule(t, h, "alice", ruleID, http.StatusNoContent)
	rules := getRules(t, h, "alice")
	if len(rules) != 0 {
		t.Fatalf("expected empty rules")
	}
}

func TestCRUD_C03_MultiUserIsolation(t *testing.T) {
	h := testutil.NewHarness(t)
	body := `{"name":"r1","symbols":["EUR/USD"],"condition":{"left":{"price":{}},"op":"gt","right":{"value":0}}}`
	ruleID := postRule(t, h, "alice", body)
	deleteRule(t, h, "bob", ruleID, http.StatusNotFound)
	rules := getRules(t, h, "alice")
	if len(rules) != 1 {
		t.Fatalf("alice rule should remain")
	}
}

func TestCRUD_C04_MultipleRules(t *testing.T) {
	h := testutil.NewHarness(t)
	postRule(t, h, "u", `{"name":"a","symbols":["EUR/USD"],"condition":{"left":{"price":{}},"op":"gt","right":{"value":0}}}`)
	postRule(t, h, "u", `{"name":"b","symbols":["BTC/USD"],"condition":{"left":{"price":{}},"op":"gt","right":{"value":0}}}`)
	rules := getRules(t, h, "u")
	if len(rules) != 2 {
		t.Fatalf("want 2 rules got %d", len(rules))
	}
}

func TestCRUD_C05_ListEmptyArray(t *testing.T) {
	h := testutil.NewHarness(t)
	raw := getRaw(t, h.Server.URL+"/users/nobody/rules")
	if !strings.Contains(raw, `"rules":[]`) {
		t.Fatalf("want empty array got %s", raw)
	}
}

func TestAlertsSinceOrderAndDedup(t *testing.T) {
	h := testutil.NewHarness(t)
	ctx := context.Background()
	repo := alertrepo.New(h.DB.Writer, h.DB.Reader)
	a1 := alertrepo.Alert{
		RuleID: "r1", UserID: "u", Symbol: "EVAL:A",
		TriggeredAt: "2026-12-12T15:00:00.000Z",
		DetectedAt:  "2026-12-12T15:01:00.000Z",
		Values:      []byte(`{"price":1}`),
	}
	a1.AlertID = ids.AlertID(a1.RuleID, a1.Symbol, a1.TriggeredAt)
	ok, err := repo.InsertIgnore(ctx, a1)
	if err != nil || !ok {
		t.Fatalf("insert: ok=%v err=%v", ok, err)
	}
	ok, err = repo.InsertIgnore(ctx, a1)
	if err != nil || ok {
		t.Fatalf("dedup: ok=%v err=%v", ok, err)
	}
	a2 := a1
	a2.TriggeredAt = "2026-12-12T15:00:01.000Z"
	a2.DetectedAt = "2026-12-12T15:02:00.000Z"
	a2.AlertID = ids.AlertID(a2.RuleID, a2.Symbol, a2.TriggeredAt)
	_, _ = repo.InsertIgnore(ctx, a2)

	since := "2026-12-12T15:01:30.000Z"
	raw := getRaw(t, h.Server.URL+"/users/u/alerts?since="+since)
	if !strings.Contains(raw, a2.AlertID) || strings.Contains(raw, a1.AlertID) {
		t.Fatalf("filter/order unexpected: %s", raw)
	}

	all := getRaw(t, h.Server.URL+"/users/u/alerts?since=2026-12-12T15:00:00.000Z")
	idx1 := strings.Index(all, a1.AlertID)
	idx2 := strings.Index(all, a2.AlertID)
	if idx1 < 0 || idx2 < 0 || idx1 > idx2 {
		t.Fatalf("ordering wrong")
	}
}

func TestHealthOpenAPIDocsAndUI(t *testing.T) {
	h := testutil.NewHarness(t)
	client := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	for _, path := range []string{"/healthz", "/openapi.yaml", "/docs"} {
		resp, err := client.Get(h.Server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s status %d", path, resp.StatusCode)
		}
	}
	ui, err := client.Get(h.Server.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer ui.Body.Close()
	if ui.StatusCode != http.StatusOK && ui.StatusCode != http.StatusMovedPermanently {
		t.Fatalf("/ status %d", ui.StatusCode)
	}
	body, _ := io.ReadAll(ui.Body)
	if ui.StatusCode == http.StatusOK && !strings.Contains(string(body), "Alert Engine") {
		t.Fatalf("missing ui stub")
	}
	apiResp, err := http.Get(h.Server.URL + "/users/x/rules")
	if err != nil {
		t.Fatal(err)
	}
	defer apiResp.Body.Close()
	if apiResp.StatusCode != http.StatusOK {
		t.Fatalf("api path status %d", apiResp.StatusCode)
	}
}

func TestEvalTicksNoAuth(t *testing.T) {
	h := testutil.NewHarness(t)
	req, _ := http.NewRequest(http.MethodPost, h.Server.URL+"/eval/ticks", strings.NewReader(`{"ticks":[]}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200 without Authorization got %d", resp.StatusCode)
	}
}

func TestHealthzVersion(t *testing.T) {
	h := testutil.NewHarness(t)
	resp, err := http.Get(h.Server.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out struct {
		Status  string `json:"status"`
		Version string `json:"version"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out.Status != "ok" || out.Version == "" {
		t.Fatalf("healthz %+v", out)
	}
}

func TestBacktestStreamIntradayRejected(t *testing.T) {
	h := testutil.NewHarness(t)
	body := `{"name":"intraday","symbols":["EUR/USD"],"condition":{"left":{"indicator":{"name":"rsi","interval":"5min","time_period":14}},"op":"lt","right":{"value":30}}}`
	ruleID := postRule(t, h, "u", body)
	req, _ := http.NewRequest(http.MethodGet, h.Server.URL+"/users/u/rules/"+ruleID+"/backtest?days=30", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status %d", resp.StatusCode)
	}
	assertErrorJSON(t, resp)
}

func TestAlertsInvalidSince(t *testing.T) {
	h := testutil.NewHarness(t)
	resp, err := http.Get(h.Server.URL + "/users/u/alerts?since=not-a-date")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status %d", resp.StatusCode)
	}
	assertErrorJSON(t, resp)
}

func TestTimeFormat(t *testing.T) {
	ts := timefmt.FormatUTC(timefmt.ParseMust("2026-12-12T15:00:00.480Z"))
	if ts != "2026-12-12T15:00:00.480Z" {
		t.Fatalf("got %s", ts)
	}
}

// helpers

type ruleItem struct {
	RuleID string `json:"rule_id"`
}

func postRule(t *testing.T, h *testutil.Harness, user, body string) string {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, h.Server.URL+"/users/"+user+"/rules", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("post %d %s", resp.StatusCode, b)
	}
	var out struct {
		RuleID string `json:"rule_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out.RuleID
}

func getRules(t *testing.T, h *testutil.Harness, user string) []ruleItem {
	t.Helper()
	raw := getRaw(t, h.Server.URL+"/users/"+user+"/rules")
	var out struct {
		Rules []ruleItem `json:"rules"`
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatal(err)
	}
	return out.Rules
}

func deleteRule(t *testing.T, h *testutil.Harness, user, ruleID string, want int) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodDelete, h.Server.URL+"/users/"+user+"/rules/"+ruleID, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != want {
		t.Fatalf("delete status %d want %d", resp.StatusCode, want)
	}
}

func getRaw(t *testing.T, url string) string {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s -> %d %s", url, resp.StatusCode, b)
	}
	return string(b)
}

func assertErrorJSON(t *testing.T, resp *http.Response) {
	t.Helper()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("want single key got %v", out)
	}
	if _, ok := out["error"].(string); !ok {
		t.Fatalf("want error string got %v", out)
	}
}

// Without TWELVEDATA_API_KEY there is no market client: backtest must fail
// loudly instead of returning 200 with an empty window (#33).
func TestBacktestWithoutMarketIsUnavailable(t *testing.T) {
	h := testutil.NewHarnessWithoutMarket(t)
	body := `{"name":"daily","symbols":["AAPL"],"condition":{"left":{"price":{}},"op":"gt","right":{"indicator":{"name":"sma","interval":"1day","time_period":20}}}}`
	ruleID := postRule(t, h, "u", body)
	resp, err := http.Get(h.Server.URL + "/users/u/rules/" + ruleID + "/backtest?days=30")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status %d, want 503", resp.StatusCode)
	}
	assertErrorJSON(t, resp)
}
