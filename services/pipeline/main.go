// pipeline: leads and deals (kanban stages). Owns the "pipeline" database. Calls accounts to validate references.
package main

import (
	"context"
	"embed"
	"net/http"

	"github.com/crevane/crevane/internal/platform/app"
	"github.com/crevane/crevane/internal/platform/auth"
	"github.com/crevane/crevane/internal/platform/config"
	"github.com/crevane/crevane/internal/platform/db"
	"github.com/crevane/crevane/internal/platform/outbox"
	"time"
)

//go:embed migrations/*.sql
var migrations embed.FS

func main() {
	app.Run(app.Spec{
		Name:       "pipeline",
		NeedsDB:    true,
		NeedsKafka: true,
		Build: func(ctx context.Context, d *app.Deps, mux *http.ServeMux) error {
			if err := db.Migrate(ctx, d.DB, migrations, "migrations", "goose_pipeline"); err != nil {
				return err
			}
			accountsURL := config.String("ACCOUNTS_URL", "http://accounts:8080")
			startOutbox(d)
			newAPI(&Store{db: d.DB}, accountsURL).routes(mux, d.Log, auth.Middleware(d.JWTSecret, d.Log))
			return nil
		},
	})
}

// startOutbox publishes committed events to Kafka in the background (at-least-once) and trims old rows.
func startOutbox(d *app.Deps) {
	relay := &outbox.Relay{DB: d.DB, Producer: d.Producer, Log: d.Log, Interval: 250 * time.Millisecond, Batch: 100}
	d.Go(relay.Run)
	d.Go(func(ctx context.Context) {
		t := time.NewTicker(10 * time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if n, err := outbox.Cleanup(ctx, d.DB, time.Hour); err == nil && n > 0 {
					d.Log.Info("outbox cleanup", "deleted", n)
				}
			}
		}
	})
}
