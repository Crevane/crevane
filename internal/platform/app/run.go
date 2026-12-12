package app

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/crevane/crevane/internal/platform/cache"
	"github.com/crevane/crevane/internal/platform/chaos"
	"github.com/crevane/crevane/internal/platform/config"
	"github.com/crevane/crevane/internal/platform/db"
	"github.com/crevane/crevane/internal/platform/httpx"
	"github.com/crevane/crevane/internal/platform/telemetry"
)

func run(ctx context.Context, log *slog.Logger, s Spec) error {
	shutdownTelemetry, err := telemetry.Setup(ctx, telemetry.Config{ServiceName: s.Name, ServiceVersion: version})
	if err != nil {
		return err
	}
	defer func() {
		fctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdownTelemetry(fctx); err != nil {
			log.Warn("telemetry shutdown", "error", err.Error())
		}
	}()

	secret, err := config.Required("JWT_SECRET")
	if err != nil {
		return err
	}
	d := &Deps{Log: log, JWTSecret: []byte(secret), Chaos: chaos.New(config.String("CHAOS_ENABLED", "false") == "true")}
	var ready []func(context.Context) error

	if s.NeedsDB {
		url, err := config.Required("DATABASE_URL")
		if err != nil {
			return err
		}
		d.DB, err = db.Connect(ctx, db.Config{URL: url, MaxConns: int32(config.Int("DB_MAX_CONNS", 10))})
		if err != nil {
			return err
		}
		defer d.DB.Close()
		ready = append(ready, d.DB.Ping)
	}
	if s.NeedsRedis {
		url, err := config.Required("REDIS_URL")
		if err != nil {
			return err
		}
		d.Redis, err = cache.Connect(ctx, url)
		if err != nil {
			return err
		}
		defer d.Redis.Close()
		ready = append(ready, func(c context.Context) error { return d.Redis.Ping(c).Err() })
	}

	mux := http.NewServeMux()
	d.Chaos.Routes(mux)
	if err := s.Build(ctx, d, mux); err != nil {
		return err
	}
	return httpx.Serve(ctx, httpx.Options{
		Name:            s.Name,
		Addr:            config.String("HTTP_ADDR", ":8080"),
		Log:             log,
		Handler:         mux,
		Ready:           ready,
		DrainDelay:      config.Duration("DRAIN_DELAY", 5*time.Second),
		ShutdownTimeout: config.Duration("SHUTDOWN_TIMEOUT", 20*time.Second),
		Middleware:      []func(http.Handler) http.Handler{d.Chaos.Middleware},
	})
}
