package server

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/carpick/hackathon-2026-12-12/api"
	alertctrl "github.com/carpick/hackathon-2026-12-12/app/alert/controller"
	rulectl "github.com/carpick/hackathon-2026-12-12/app/rule/controller"
	streamctrl "github.com/carpick/hackathon-2026-12-12/app/stream/controller"
	"github.com/carpick/hackathon-2026-12-12/internal/config"
	"github.com/carpick/hackathon-2026-12-12/internal/version"
	"github.com/carpick/hackathon-2026-12-12/web"
	"github.com/gin-gonic/gin"
)

type Deps struct {
	Rule   *rulectl.Controller
	Alert  *alertctrl.Controller
	Stream *streamctrl.Controller
}

func NewRouter(cfg config.Config, log *slog.Logger, deps Deps) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(RequestID())
	router.Use(SlogLogger(log))
	router.Use(CORS())

	router.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "version": version.Version})
	})
	router.GET("/openapi.yaml", func(c *gin.Context) {
		c.Data(http.StatusOK, "application/yaml", api.OpenAPISpec)
	})
	router.GET("/docs", docsHandler)

	users := router.Group("/users/:user_id")
	{
		users.POST("/rules", deps.Rule.Create)
		users.GET("/rules", deps.Rule.List)
		users.DELETE("/rules/:rule_id", deps.Rule.Delete)
		users.GET("/rules/:rule_id/backtest", deps.Rule.Backtest)
		users.GET("/alerts", deps.Alert.List)
	}

	evalGroup := router.Group("/eval")
	if deps.Stream != nil {
		evalGroup.POST("/ticks", deps.Stream.PostTicks)
	}

	web.Register(router)
	return router
}

func Run(cfg config.Config, log *slog.Logger, deps Deps) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	return RunWithContext(ctx, cfg, log, deps)
}

func RunWithContext(ctx context.Context, cfg config.Config, log *slog.Logger, deps Deps) error {
	router := NewRouter(cfg, log, deps)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		log.Info("listening", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("server error", "err", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func docsHandler(c *gin.Context) {
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(docsHTML))
}

const docsHTML = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8"/>
  <meta name="viewport" content="width=device-width, initial-scale=1"/>
  <title>Alert Engine API</title>
  <style>
    html, body { margin: 0; height: 100%; background: #09090b; }
    noscript {
      display: block;
      font-family: system-ui, sans-serif;
      max-width: 40rem;
      margin: 2rem auto;
      padding: 0 1rem;
      line-height: 1.5;
      color: #e4e4e7;
    }
    noscript a { color: #34d399; }
  </style>
</head>
<body>
  <noscript>
    <h1>Alert Engine API</h1>
    <p>JavaScript is required for the interactive API reference. You can still use:</p>
    <ul>
      <li><a href="/openapi.yaml">OpenAPI spec (/openapi.yaml)</a></li>
      <li><a href="/healthz">Health check (/healthz)</a></li>
    </ul>
  </noscript>
  <div id="app"></div>
  <script src="https://cdn.jsdelivr.net/npm/@scalar/api-reference"></script>
  <script>
    Scalar.createApiReference('#app', {
      url: '/openapi.yaml',
      forceDarkModeState: 'dark',
      hideDarkModeToggle: true,
    });
  </script>
</body>
</html>`
