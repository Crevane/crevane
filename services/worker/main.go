// worker: consumes domain events from Kafka and maintains the activity timeline and notifications.
// Demonstrates at-least-once processing with an idempotency ledger, bounded retries with backoff, a DLQ,
// per-partition ordering with a worker pool, and consumer-lag / freshness metrics.
package main

import (
	"context"
	"embed"
	"net/http"

	"github.com/crevane/crevane/internal/platform/app"
	"github.com/crevane/crevane/internal/platform/auth"
	"github.com/crevane/crevane/internal/platform/config"
	"github.com/crevane/crevane/internal/platform/db"
	"github.com/crevane/crevane/internal/platform/events"
	"github.com/crevane/crevane/internal/platform/kafka"
)

//go:embed migrations/*.sql
var migrations embed.FS

func main() {
	app.Run(app.Spec{
		Name:    "worker",
		NeedsDB: true,
		Build: func(ctx context.Context, d *app.Deps, mux *http.ServeMux) error {
			if err := db.Migrate(ctx, d.DB, migrations, "migrations", "goose_worker"); err != nil {
				return err
			}
			routes(mux, d.Log, d.DB, auth.Middleware(d.JWTSecret, d.Log))

			c, err := kafka.NewConsumer(kafka.ConsumerConfig{
				Brokers:    kafka.Brokers("redpanda.crevane:9092"),
				Group:      "worker-activity",
				ClientID:   "worker",
				Topics:     []string{events.TopicAccounts, events.TopicLeads, events.TopicDeals},
				Workers:    config.Int("CONSUMER_WORKERS", 4),
				MaxRetries: config.Int("CONSUMER_MAX_RETRIES", 3),
				DLQTopic:   events.TopicDLQ,
				Log:        d.Log,
				Handler:    NewProcessor(d.DB, d.Chaos).Handle,
			})
			if err != nil {
				return err
			}
			d.Go(c.Run)
			return nil
		},
	})
}
