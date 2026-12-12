package cmd

import (
	"context"
	"log/slog"
	"os"

	alertctrl "github.com/carpick/hackathon-2026-12-12/app/alert/controller"
	alertrepo "github.com/carpick/hackathon-2026-12-12/app/alert/repository"
	alertsvc "github.com/carpick/hackathon-2026-12-12/app/alert/service"
	"github.com/carpick/hackathon-2026-12-12/app/backtest"
	rulectl "github.com/carpick/hackathon-2026-12-12/app/rule/controller"
	rulerepo "github.com/carpick/hackathon-2026-12-12/app/rule/repository"
	rulesvc "github.com/carpick/hackathon-2026-12-12/app/rule/service"
	"github.com/carpick/hackathon-2026-12-12/app/stream"
	streamctrl "github.com/carpick/hackathon-2026-12-12/app/stream/controller"
	streamrepo "github.com/carpick/hackathon-2026-12-12/app/stream/repository"
	"github.com/carpick/hackathon-2026-12-12/app/stream/worker"
	"github.com/carpick/hackathon-2026-12-12/internal/config"
	"github.com/carpick/hackathon-2026-12-12/internal/marketcache"
	"github.com/carpick/hackathon-2026-12-12/internal/server"
	"github.com/carpick/hackathon-2026-12-12/internal/storage"
	"github.com/carpick/hackathon-2026-12-12/internal/twelvedata"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(&cobra.Command{
		Use:   "serve",
		Short: "Start the HTTP API server",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			log := newLogger(cfg.LogLevel)
			if err := os.MkdirAll(dirOf(cfg.DBPath), 0o755); err != nil {
				return err
			}
			db, err := storage.Open(cfg.DBPath)
			if err != nil {
				return err
			}
			defer db.Close()

			ruleRepo := rulerepo.New(db.Writer, db.Reader)
			alertRepo := alertrepo.New(db.Writer, db.Reader)
			stateRepo := streamrepo.New(db.Writer, db.Reader)

			streamSvc := stream.NewService(log, stateRepo, alertRepo, ruleRepo)
			streamSvc.SetWarmupFetcher(stream.NewHTTPWarmupFetcher(cfg.TwelveDataAPIKey))
			if err := streamSvc.Bootstrap(context.Background()); err != nil {
				return err
			}
			defer streamSvc.Close()

			wsWorker := worker.New(log, cfg.TwelveDataAPIKey, streamSvc)
			wsWorker.Start()
			defer wsWorker.Stop()

			ruleSvc := rulesvc.New(ruleRepo)
			if cfg.TwelveDataAPIKey != "" {
				cacheRepo := marketcache.New(db.Writer)
				td := twelvedata.NewClient(cfg.TwelveDataAPIKey,
					twelvedata.WithCreditLimit(cfg.TwelveDataCreditLimit),
					twelvedata.WithCache(cacheRepo.Get, cacheRepo.Put),
				)
				var market backtest.MarketData = td
				ruleSvc.SetBacktest(market, nil)
			}

			deps := server.Deps{
				Rule:   rulectl.New(log, ruleSvc, ruleRepo, streamSvc),
				Alert:  alertctrl.New(alertsvc.New(alertRepo)),
				Stream: streamctrl.New(streamSvc),
			}
			return server.Run(cfg, log, deps)
		},
	})
}

func newLogger(level string) *slog.Logger {
	var lvl slog.Level
	switch level {
	case "debug":
		lvl = slog.LevelDebug
	case "warn", "warning":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lvl}))
}
