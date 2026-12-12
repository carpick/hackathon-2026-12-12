package stream_test

import (
	"fmt"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/carpick/hackathon-2026-12-12/internal/testutil"
	"github.com/carpick/hackathon-2026-12-12/internal/timefmt"
)

func TestHighLoadStream(t *testing.T) {
	if testing.Short() {
		t.Skip("short mode")
	}
	h := testutil.NewHarness(t)
	const users = 200
	const rulesPerUser = 10
	const symbols = 50
	ruleBody := `{"name":"%s","symbols":["%s"],"condition":{"left":{"indicator":{"name":"rsi","interval":"1min","time_period":14}},"op":"lt","right":{"value":1}}}`
	for u := 0; u < users; u++ {
		user := fmt.Sprintf("load-%d", u)
		for r := 0; r < rulesPerUser; r++ {
			sym := fmt.Sprintf("EVAL:L%d", r%symbols)
			postRule(t, h, user, fmt.Sprintf(ruleBody, fmt.Sprintf("r%d", r), sym))
		}
	}
	base := time.Date(2026, 12, 12, 8, 0, 0, 0, time.UTC)
	var latencies []time.Duration
	var mu sync.Mutex
	var wg sync.WaitGroup
	for s := 0; s < symbols; s++ {
		sym := fmt.Sprintf("EVAL:L%d", s)
		wg.Add(1)
		go func(sym string) {
			defer wg.Done()
			for i := 0; i < 40; i++ {
				start := time.Now()
				ts := base.Add(time.Duration(i)*time.Minute + time.Duration(s)*time.Second)
				postTicks(t, h, tickLine(sym, float64(50+i), ts))
				mu.Lock()
				latencies = append(latencies, time.Since(start))
				mu.Unlock()
			}
		}(sym)
	}
	wg.Wait()
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	p99 := latencies[len(latencies)*99/100]
	if p99 > time.Second {
		t.Fatalf("p99 latency %v exceeds 1s", p99)
	}
}

func BenchmarkStreamTick(b *testing.B) {
	h := testutil.NewHarness(b)
	body := `{"name":"b","symbols":["EVAL:BENCH"],"condition":{"left":{"indicator":{"name":"ema","interval":"1min","time_period":10}},"op":"gt","right":{"value":0}}}`
	postRule(b, h, "u", body)
	ts := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		postTicks(b, h, `[{"symbol":"EVAL:BENCH","price":`+formatPrice(float64(i))+`,"timestamp":"`+timefmt.FormatUTC(ts.Add(time.Duration(i)*time.Second))+`"}]`)
	}
}
