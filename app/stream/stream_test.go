package stream_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/carpick/hackathon-2026-12-12/internal/testutil"
	"github.com/carpick/hackathon-2026-12-12/internal/timefmt"
)

type streamCase struct {
	ID            string          `json:"id"`
	Description   string          `json:"description"`
	Rule          json.RawMessage `json:"rule"`
	ExpectedCount int             `json:"expected_count"`
}

func TestPublicStreamCases(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "evals", "public_cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases struct {
		Stream []streamCase `json:"stream"`
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases.Stream {
		tc := tc
		t.Run(tc.ID, func(t *testing.T) {
			h := testutil.NewHarness(t)
			postRule(t, h, "eval-user", string(tc.Rule))
			for i := 0; i < 5; i++ {
				ts := timefmt.FormatUTC(time.Date(2026, 12, 12, 15, 0, i, 0, time.UTC))
				sym := firstSymbol(t, tc.Rule)
				postTicks(t, h, `[{"symbol":"`+sym+`","price":`+itoa(1+i)+`,"timestamp":"`+ts+`"}]`)
			}
			n := alertCount(t, h, "eval-user")
			if n != tc.ExpectedCount {
				t.Fatalf("alerts %d want %d", n, tc.ExpectedCount)
			}
		})
	}
}

func TestCrossesAboveFiresOnce(t *testing.T) {
	h := testutil.NewHarness(t)
	body := `{"name":"cross","symbols":["EVAL:X"],"condition":{"left":{"price":{}},"op":"crosses_above","right":{"value":0}}}`
	postRule(t, h, "u", body)
	postTicks(t, h, `[{"symbol":"EVAL:X","price":-1,"timestamp":"2026-12-12T10:00:00.000Z"}]`)
	postTicks(t, h, `[{"symbol":"EVAL:X","price":1,"timestamp":"2026-12-12T10:00:01.000Z"}]`)
	if alertCount(t, h, "u") != 1 {
		t.Fatal("expected one alert on crossing")
	}
	postTicks(t, h, `[{"symbol":"EVAL:X","price":2,"timestamp":"2026-12-12T10:00:02.000Z"}]`)
	if alertCount(t, h, "u") != 1 {
		t.Fatal("expected no duplicate while matched")
	}
	postTicks(t, h, `[{"symbol":"EVAL:X","price":-1,"timestamp":"2026-12-12T10:00:03.000Z"}]`)
	postTicks(t, h, `[{"symbol":"EVAL:X","price":1,"timestamp":"2026-12-12T10:00:04.000Z"}]`)
	if alertCount(t, h, "u") != 2 {
		t.Fatal("expected re-arm fire")
	}
}

func TestEvalTicksOutOfOrderNoSideEffects(t *testing.T) {
	h := testutil.NewHarness(t)
	body := `{"name":"r","symbols":["EVAL:Y"],"condition":{"left":{"price":{}},"op":"gt","right":{"value":0}}}`
	postRule(t, h, "u", body)
	postTicks(t, h, `[{"symbol":"EVAL:Y","price":1,"timestamp":"2026-12-12T12:00:00.000Z"}]`)
	before := alertCount(t, h, "u")

	req, _ := http.NewRequest(http.MethodPost, h.Server.URL+"/eval/ticks", strings.NewReader(
		`{"ticks":[{"symbol":"EVAL:Y","price":2,"timestamp":"2026-12-12T11:00:00.000Z"}]}`,
	))
	req.Header.Set("Authorization", "Bearer "+h.EvalTok)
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
	if alertCount(t, h, "u") != before {
		t.Fatal("out-of-order batch must not change alerts")
	}
}

func TestTriggeredDetectedFormat(t *testing.T) {
	h := testutil.NewHarness(t)
	postRule(t, h, "u", `{"name":"r","symbols":["EVAL:Z"],"condition":{"left":{"price":{}},"op":"gt","right":{"value":0}}}`)
	postTicks(t, h, `[{"symbol":"EVAL:Z","price":1,"timestamp":"2026-12-12T14:00:00.480Z"}]`)
	raw := getAlerts(t, h, "u", "2026-12-12T00:00:00.000Z")
	var out struct {
		Alerts []struct {
			TriggeredAt string `json:"triggered_at"`
			DetectedAt  string `json:"detected_at"`
		} `json:"alerts"`
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Alerts) != 1 {
		t.Fatal("expected alert")
	}
	a := out.Alerts[0]
	if a.TriggeredAt != "2026-12-12T14:00:00.480Z" {
		t.Fatalf("triggered_at %s", a.TriggeredAt)
	}
	if a.DetectedAt < a.TriggeredAt {
		t.Fatalf("detected_at %s before triggered_at %s", a.DetectedAt, a.TriggeredAt)
	}
	if !strings.HasSuffix(a.DetectedAt, "Z") || !strings.Contains(a.DetectedAt, ".") {
		t.Fatalf("detected_at format %s", a.DetectedAt)
	}
}

func TestEvalTicksMissingPriceRejected(t *testing.T) {
	h := testutil.NewHarness(t)
	postRule(t, h, "u", `{"name":"r","symbols":["EVAL:P"],"condition":{"left":{"price":{}},"op":"gt","right":{"value":0}}}`)
	req, _ := http.NewRequest(http.MethodPost, h.Server.URL+"/eval/ticks", strings.NewReader(
		`{"ticks":[{"symbol":"EVAL:P","timestamp":"2026-12-12T16:00:00.000Z"}]}`,
	))
	req.Header.Set("Authorization", "Bearer "+h.EvalTok)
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
}

func TestRuleDeleteCleansRuleStates(t *testing.T) {
	h := testutil.NewHarness(t)
	body := `{"name":"r","symbols":["EVAL:DEL"],"condition":{"left":{"price":{}},"op":"gt","right":{"value":0}}}`
	ruleID := postRule(t, h, "u", body)
	postTicks(t, h, `[{"symbol":"EVAL:DEL","price":1,"timestamp":"2026-12-12T16:00:00.000Z"}]`)
	deleteRule(t, h, "u", ruleID)
	var n int
	err := h.DB.Reader.QueryRow(`SELECT COUNT(*) FROM rule_states WHERE rule_id = ?`, ruleID).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("rule_states rows %d want 0", n)
	}
}

func TestRuleDeleteStopsAlerts(t *testing.T) {
	h := testutil.NewHarness(t)
	body := `{"name":"r","symbols":["EVAL:D"],"condition":{"left":{"price":{}},"op":"gt","right":{"value":-100}}}`
	ruleID := postRule(t, h, "u", body)
	postTicks(t, h, `[{"symbol":"EVAL:D","price":1,"timestamp":"2026-12-12T16:00:00.000Z"}]`)
	deleteRule(t, h, "u", ruleID)
	postTicks(t, h, `[{"symbol":"EVAL:D","price":2,"timestamp":"2026-12-12T16:00:01.000Z"}]`)
	if alertCount(t, h, "u") != 1 {
		t.Fatalf("alerts after delete")
	}
}

func TestConcurrentSymbolsRace(t *testing.T) {
	h := testutil.NewHarness(t)
	postRule(t, h, "u", `{"name":"a","symbols":["EVAL:A1"],"condition":{"left":{"price":{}},"op":"gt","right":{"value":0}}}`)
	postRule(t, h, "u", `{"name":"b","symbols":["EVAL:B1"],"condition":{"left":{"price":{}},"op":"gt","right":{"value":0}}}`)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(2)
		i := i
		go func() {
			defer wg.Done()
			ts := timefmt.FormatUTC(time.Date(2026, 12, 12, 17, 0, i, 0, time.UTC))
			postTicks(t, h, `[{"symbol":"EVAL:A1","price":`+itoa(i+1)+`,"timestamp":"`+ts+`"}]`)
		}()
		go func() {
			defer wg.Done()
			ts := timefmt.FormatUTC(time.Date(2026, 12, 12, 18, 0, i, 0, time.UTC))
			postTicks(t, h, `[{"symbol":"EVAL:B1","price":`+itoa(i+1)+`,"timestamp":"`+ts+`"}]`)
		}()
		wg.Wait()
	}
	if alertCount(t, h, "u") != 2 {
		t.Fatalf("expected two alerts total")
	}
}

func TestRestartR01R02R03(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "restart.db")
	h1 := testutil.NewHarnessAt(t, dbPath)
	ruleBody := `{"name":"R02","symbols":["EVAL:BTC"],"condition":{"left":{"price":{}},"op":"gt","right":{"value":0}}}`
	postRule(t, h1, "alice", ruleBody)
	postTicks(t, h1, `[{"symbol":"EVAL:BTC","price":100,"timestamp":"2026-12-12T18:00:00.000Z"}]`)
	if alertCount(t, h1, "alice") != 1 {
		t.Fatal("first alert")
	}

	syms, err := h1.StateRepo.LoadSymbolStates(context.Background())
	if err != nil || len(syms) == 0 {
		t.Fatalf("symbol state missing: %v", err)
	}

	h1.CloseServer()
	h2 := testutil.ReopenHarnessAt(t, dbPath)
	if alertCount(t, h2, "alice") != 1 {
		t.Fatal("alerts should persist")
	}
	postTicks(t, h2, `[{"symbol":"EVAL:BTC","price":101,"timestamp":"2026-12-12T18:00:01.000Z"}]`)
	if alertCount(t, h2, "alice") != 1 {
		t.Fatal("R02: matched rule must not fire again")
	}

	postRule(t, h2, "alice", `{"name":"R03","symbols":["EVAL:ETH"],"condition":{"left":{"price":{}},"op":"gt","right":{"value":0}}}`)
	postTicks(t, h2, `[{"symbol":"EVAL:ETH","price":1,"timestamp":"2026-12-12T18:00:02.000Z"}]`)
	if alertCount(t, h2, "alice") != 2 {
		t.Fatal("R03: new rule after restart should fire")
	}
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
		t.Fatalf("post rule %d %s", resp.StatusCode, b)
	}
	var out struct {
		RuleID string `json:"rule_id"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return out.RuleID
}

func postTicks(t *testing.T, h *testutil.Harness, body string) {
	t.Helper()
	if strings.HasPrefix(strings.TrimSpace(body), "[") {
		body = `{"ticks":` + body + `}`
	}
	req, _ := http.NewRequest(http.MethodPost, h.Server.URL+"/eval/ticks", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+h.EvalTok)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("ticks %d %s", resp.StatusCode, b)
	}
}

func deleteRule(t *testing.T, h *testutil.Harness, user, ruleID string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodDelete, h.Server.URL+"/users/"+user+"/rules/"+ruleID, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}

func alertCount(t *testing.T, h *testutil.Harness, user string) int {
	t.Helper()
	raw := getAlerts(t, h, user, "1970-01-01T00:00:00.000Z")
	var out struct {
		Alerts []json.RawMessage `json:"alerts"`
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatal(err)
	}
	return len(out.Alerts)
}

func getAlerts(t *testing.T, h *testutil.Harness, user, since string) string {
	t.Helper()
	resp, err := http.Get(h.Server.URL + "/users/" + user + "/alerts?since=" + since)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func firstSymbol(t *testing.T, rule json.RawMessage) string {
	t.Helper()
	var r struct {
		Symbols []string `json:"symbols"`
	}
	if err := json.Unmarshal(rule, &r); err != nil || len(r.Symbols) == 0 {
		t.Fatal("rule symbols")
	}
	return r.Symbols[0]
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

var _ = bytes.Reader{}
