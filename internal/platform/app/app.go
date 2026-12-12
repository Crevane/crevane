// Package app is the common service bootstrap: config -> telemetry -> deps -> HTTP server -> graceful shutdown.
package app

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/crevane/crevane/internal/platform/chaos"
	"github.com/crevane/crevane/internal/platform/telemetry"
)

var version = "dev" // set with -ldflags "-X .../app.version=..."

type Spec struct {
	Name       string
	NeedsDB    bool
	NeedsRedis bool
	// Build wires routes. mux is the application mux; auth-protected routes are the service's concern.
	Build func(ctx context.Context, d *Deps, mux *http.ServeMux) error
}

type Deps struct {
	Log       *slog.Logger
	DB        *pgxpool.Pool
	Redis     *redis.Client
	JWTSecret []byte
	Chaos     *chaos.Injector
}

func Run(s Spec) {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	log := telemetry.NewLogger(s.Name, version)
	if err := run(ctx, log, s); err != nil {
		log.Error("service exited with error", "error", err.Error())
		os.Exit(1)
	}
	log.Info("service stopped cleanly")
}
