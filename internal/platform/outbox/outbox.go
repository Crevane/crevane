// Package outbox implements the transactional outbox pattern.
//
// A service inserts an event row in the SAME database transaction as its state change, so "state changed" and "event
// will be published" are atomic (no dual-write problem). A Relay polls unpublished rows and produces them to Kafka at
// least once; consumers must therefore be idempotent. The producing request's W3C trace context is persisted with the
// row, so the Kafka publish span and downstream consumer spans stay in the SAME trace as the original HTTP request.
//
// Required table (add to the service's migration, see Migration below).
package outbox

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/crevane/crevane/internal/platform/events"
)

// Migration is the goose SQL every outbox user adds (kept here as documentation and for tests).
const Migration = `
CREATE TABLE outbox (
    id           bigserial PRIMARY KEY,
    topic        text  NOT NULL,
    key          text  NOT NULL,
    payload      jsonb NOT NULL,
    traceparent  text  NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now(),
    published_at timestamptz
);
CREATE INDEX outbox_unpublished_idx ON outbox (id) WHERE published_at IS NULL;`

// Add enqueues an event inside the caller's transaction. Call it BEFORE commit.
func Add(ctx context.Context, tx pgx.Tx, topic string, e events.Envelope) error {
	carrier := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, carrier)
	payload, err := json.Marshal(e)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO outbox (topic, key, payload, traceparent) VALUES ($1,$2,$3,$4)`,
		topic, e.Subject, payload, carrier["traceparent"])
	return err
}

type Producer interface {
	ProduceSync(ctx context.Context, rs ...*kgo.Record) kgo.ProduceResults
}

type Relay struct {
	DB       *pgxpool.Pool
	Producer Producer
	Log      *slog.Logger
	Interval time.Duration
	Batch    int
}

// Run polls until ctx is done. Multiple replicas are safe: FOR UPDATE SKIP LOCKED gives each batch to one relay.
func (r *Relay) Run(ctx context.Context) {
	m := otel.Meter("crevane.outbox")
	published, _ := m.Int64Counter("crevane.outbox.published", metric.WithDescription("Outbox events published to Kafka"))
	failures, _ := m.Int64Counter("crevane.outbox.publish_failures", metric.WithDescription("Outbox publish batch failures"))
	lag, _ := m.Float64Histogram("crevane.outbox.publish_delay", metric.WithUnit("s"),
		metric.WithDescription("Delay between event creation (commit) and publish"), metric.WithExplicitBucketBoundaries(0.01, 0.05, 0.1, 0.5, 1, 5, 30, 120))
	pending, _ := m.Int64ObservableGauge("crevane.outbox.pending", metric.WithDescription("Unpublished outbox rows (backlog)"))
	_, _ = m.RegisterCallback(func(c context.Context, o metric.Observer) error {
		var n int64
		if err := r.DB.QueryRow(c, `SELECT count(*) FROM outbox WHERE published_at IS NULL`).Scan(&n); err == nil {
			o.ObserveInt64(pending, n)
		}
		return nil
	}, pending)

	tick := time.NewTicker(r.Interval)
	defer tick.Stop()
	tracer := otel.Tracer("crevane.outbox")
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		for { // drain until a batch comes back short
			n, err := r.publishBatch(ctx, tracer, published, lag)
			if err != nil {
				failures.Add(ctx, 1)
				r.Log.ErrorContext(ctx, "outbox relay batch failed", "error", err.Error())
				break
			}
			if n < r.Batch {
				break
			}
		}
	}
}

func (r *Relay) publishBatch(ctx context.Context, tracer trace.Tracer, published metric.Int64Counter, lag metric.Float64Histogram) (int, error) {
	tx, err := r.DB.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `SELECT id, topic, key, payload, traceparent, created_at FROM outbox
		WHERE published_at IS NULL ORDER BY id LIMIT $1 FOR UPDATE SKIP LOCKED`, r.Batch)
	if err != nil {
		return 0, err
	}
	type row struct {
		id          int64
		topic, key  string
		payload     []byte
		traceparent string
		created     time.Time
	}
	var batch []row
	for rows.Next() {
		var x row
		if err := rows.Scan(&x.id, &x.topic, &x.key, &x.payload, &x.traceparent, &x.created); err != nil {
			rows.Close()
			return 0, err
		}
		batch = append(batch, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(batch) == 0 {
		return 0, err
	}

	recs := make([]*kgo.Record, len(batch))
	for i, x := range batch {
		// Restore the original request's trace context so the "publish" span (created by the kafka hook) is a child of it.
		parent := otel.GetTextMapPropagator().Extract(context.Background(), propagation.MapCarrier{"traceparent": x.traceparent})
		pctx, span := tracer.Start(parent, "outbox relay", trace.WithSpanKind(trace.SpanKindInternal),
			trace.WithAttributes(attribute.Int64("outbox.id", x.id), attribute.String("messaging.destination.name", x.topic)))
		recs[i] = &kgo.Record{Topic: x.topic, Key: []byte(x.key), Value: x.payload, Context: pctx}
		defer span.End()
	}
	if err := r.Producer.ProduceSync(ctx, recs...).FirstErr(); err != nil {
		return 0, err
	}
	ids := make([]int64, len(batch))
	now := time.Now()
	for i, x := range batch {
		ids[i] = x.id
		lag.Record(ctx, now.Sub(x.created).Seconds())
	}
	if _, err := tx.Exec(ctx, `UPDATE outbox SET published_at=now() WHERE id = ANY($1)`, ids); err != nil {
		return 0, err // events were produced but not marked: they will be re-sent (at-least-once)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	published.Add(ctx, int64(len(batch)))
	return len(batch), nil
}

// Cleanup deletes published rows older than retention (run periodically to keep the table small).
func Cleanup(ctx context.Context, db *pgxpool.Pool, retention time.Duration) (int64, error) {
	tag, err := db.Exec(ctx, `DELETE FROM outbox WHERE published_at IS NOT NULL AND published_at < now() - $1::interval`, retention.String())
	return tag.RowsAffected(), err
}
