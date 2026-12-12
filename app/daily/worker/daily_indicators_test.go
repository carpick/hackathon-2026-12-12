package worker_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	alertrepo "github.com/carpick/hackathon-2026-12-12/app/alert/repository"
	dailyrepo "github.com/carpick/hackathon-2026-12-12/app/daily/repository"
	"github.com/carpick/hackathon-2026-12-12/app/daily/worker"
	"github.com/carpick/hackathon-2026-12-12/app/indicators"
	"github.com/carpick/hackathon-2026-12-12/internal/twelvedata"
)

// risingMarket serves 80 steadily rising daily closes ending 2026-12-11.
type risingMarket struct{}

func (risingMarket) DailySeries(context.Context, string, int, string) ([]indicators.Candle, error) {
	end := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	const n = 80
	out := make([]indicators.Candle, n)
	for i := 0; i < n; i++ {
		d := end.AddDate(0, 0, i-(n-1))
		px := 100 + float64(i)
		out[i] = indicators.Candle{Datetime: d.Format("2006-01-02"), Open: px, High: px, Low: px, Close: px, Volume: 1}
	}
	return out, nil
}

func (risingMarket) ResolveField(context.Context, string, string) (float64, bool, error) {
	return 0, false, nil
}

func (risingMarket) FetchNews(context.Context, string) ([]twelvedata.Article, error) { return nil, nil }

func (risingMarket) NewsDisabled() bool { return true }

// Live daily rules on macd/bbands must resolve the same context keys as the engine
// (previously the scheduler built "indicator:macd:1day:0" and these never fired).
func TestDailyMACDAndBBandsRulesFire(t *testing.T) {
	cases := map[string]string{
		"macd-default": `{"left":{"indicator":{"name":"macd","interval":"1day"}},"op":"gt","right":{"value":0}}`,
		"macd-custom":  `{"left":{"indicator":{"name":"macd","interval":"1day","fast_period":3,"slow_period":6,"signal_period":2,"output":"macd_signal"}},"op":"gt","right":{"value":0}}`,
		"bbands-lower": `{"left":{"indicator":{"name":"bbands","interval":"1day","time_period":20,"sd":1.5,"output":"lower_band"}},"op":"lt","right":{"price":{}}}`,
	}
	for name, cond := range cases {
		t.Run(name, func(t *testing.T) {
			db, _ := openTestDB(t)
			_, err := db.Exec(`INSERT INTO rules (rule_id, user_id, name, symbols_json, condition_json, mode, created_at)
VALUES ('r1','u1','d', '["AAPL"]', ?, 'daily', ?)`, cond, ruleCreatedBeforeNews())
			if err != nil {
				t.Fatal(err)
			}
			log := slog.New(slog.NewTextHandler(io.Discard, nil))
			w := worker.New(log, db, dailyrepo.New(db, db), alertrepo.New(db, db), risingMarket{}, worker.Config{
				Now: func() time.Time { return time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC) },
			})
			if err := w.Tick(context.Background()); err != nil {
				t.Fatal(err)
			}
			var trig, det, values string
			err = db.QueryRow(`SELECT triggered_at, detected_at, values_json FROM alerts WHERE rule_id='r1'`).Scan(&trig, &det, &values)
			if err != nil {
				t.Fatalf("expected one daily alert: %v", err)
			}
			if trig != "2026-12-11T00:00:00.000Z" {
				t.Fatalf("triggered_at %q, want RFC 3339 bar date", trig)
			}
			if det != "2026-12-12T15:00:00.000Z" {
				t.Fatalf("detected_at %q, want millisecond RFC 3339 UTC", det)
			}
		})
	}
}
