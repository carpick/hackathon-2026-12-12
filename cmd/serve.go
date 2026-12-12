package cmd

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	alertctrl "github.com/carpick/hackathon-2026-12-12/app/alert/controller"
	alertrepo "github.com/carpick/hackathon-2026-12-12/app/alert/repository"
	alertsvc "github.com/carpick/hackathon-2026-12-12/app/alert/service"
	"github.com/carpick/hackathon-2026-12-12/app/backtest"
	dailyrepo "github.com/carpick/hackathon-2026-12-12/app/daily/repository"
	dailyworker "github.com/carpick/hackathon-2026-12-12/app/daily/worker"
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

			// One Twelve Data client serves backtest, the daily scheduler and stream
			// warm-up, so every REST call shares the same per-minute credit budget.
			var td *twelvedata.Client
			if cfg.TwelveDataAPIKey != "" {
				cacheRepo := marketcache.New(db.Writer)
				td = twelvedata.NewClient(cfg.TwelveDataAPIKey,
					twelvedata.WithCreditLimit(cfg.TwelveDataCreditLimit),
					twelvedata.WithCache(cacheRepo.Get, cacheRepo.Put),
					twelvedata.NewsPath(cfg.TwelveDataNewsPath),
				)
			} else {
				log.Warn("TWELVEDATA_API_KEY is not set: live stream, daily scheduler and backtest are disabled (backtest returns 503)")
			}

			streamSvc := stream.NewService(log, stateRepo, alertRepo, ruleRepo)
			if td != nil {
				streamSvc.SetWarmupFetcher(td)
			}
			if err := streamSvc.Bootstrap(context.Background()); err != nil {
				return err
			}
			defer streamSvc.Close()

			wsWorker := worker.New(log, cfg.TwelveDataAPIKey, streamSvc)
			wsWorker.Start()
			defer wsWorker.Stop()

			ruleSvc := rulesvc.New(ruleRepo)
			var schedulerMarket dailyworker.Market
			if td != nil {
				var market backtest.MarketData = td
				ruleSvc.SetBacktest(market, nil)
				schedulerMarket = td
			}

			deps := server.Deps{
				Rule:   rulectl.New(log, ruleSvc, ruleRepo, streamSvc),
				Alert:  alertctrl.New(alertsvc.New(alertRepo)),
				Stream: streamctrl.New(streamSvc),
			}
			ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			var dailyW *dailyworker.Worker
			if schedulerMarket != nil {
				dailyW = dailyworker.New(log, db.Writer, dailyrepo.New(db.Writer, db.Reader), alertRepo, schedulerMarket, dailyworker.Config{
					PollInterval: cfg.WorkerPollInterval,
				})
				go dailyW.Run(ctx)
			}
			runErr := server.RunWithContext(ctx, cfg, log, deps)
			if dailyW != nil {
				dailyW.Wait()
			}
			return runErr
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
