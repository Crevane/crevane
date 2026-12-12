package main

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/crevane/crevane/internal/platform/chaos"
	"github.com/crevane/crevane/internal/platform/events"
	"github.com/crevane/crevane/internal/platform/kafka"
)

const consumerName = "worker-activity"

type Processor struct {
	db         *pgxpool.Pool
	chaos      *chaos.Injector
	duplicates metric.Int64Counter
	unknown    metric.Int64Counter
}

func NewProcessor(db *pgxpool.Pool, c *chaos.Injector) *Processor {
	m := otel.Meter("crevane.worker")
	dup, _ := m.Int64Counter("crevane.worker.duplicates", metric.WithDescription("Redelivered events skipped by the idempotency ledger"))
	unk, _ := m.Int64Counter("crevane.worker.unknown_events", metric.WithDescription("Events with an unknown type (forward compatibility)"))
	return &Processor{db: db, chaos: c, duplicates: dup, unknown: unk}
}

// Handle is idempotent: the ledger insert and all effects share one transaction, so a crash or redelivery never
// produces a half-applied or double-applied event.
func (p *Processor) Handle(ctx context.Context, rec *kgo.Record) error {
	env, err := events.Decode(rec.Value)
	if err != nil {
		return err // wraps events.ErrInvalid -> dead-lettered immediately (poison message)
	}
	title, summary, notify, err := describe(env)
	if err != nil {
		return fmt.Errorf("%w: %v", kafka.ErrPermanent, err)
	}
	if title == "" {
		p.unknown.Add(ctx, 1, metric.WithAttributes(attribute.String("type", boundedType(env.Type))))
		return nil // ignore event types we do not care about
	}

	// Simulated downstream dependency (email/push provider). Chaos can slow or fail it to drill retry/DLQ behaviour.
	if notify {
		if err := p.sendNotification(ctx, env); err != nil {
			return err
		}
	}

	tx, err := p.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `INSERT INTO processed_events (consumer, event_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`, consumerName, env.ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		p.duplicates.Add(ctx, 1)
		trace.SpanFromContext(ctx).SetAttributes(attribute.Bool("event.duplicate", true))
		return nil
	}
	if _, err := tx.Exec(ctx, `INSERT INTO activities (tenant_id, event_id, type, subject, summary, occurred_at) VALUES ($1,$2,$3,$4,$5,$6)`,
		env.TenantID, env.ID, env.Type, env.Subject, summary, env.Time); err != nil {
		return err
	}
	if notify {
		if _, err := tx.Exec(ctx, `INSERT INTO notifications (tenant_id, event_id, title, body) VALUES ($1,$2,$3,$4)`, env.TenantID, env.ID, title, summary); err != nil {
			return err
		}
	}
	return commit(ctx, tx)
}

func commit(ctx context.Context, tx pgx.Tx) error { return tx.Commit(ctx) }

func (p *Processor) sendNotification(ctx context.Context, env events.Envelope) error {
	ctx, span := otel.Tracer("crevane.worker").Start(ctx, "notify.send", trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(attribute.String("notify.channel", "inapp"), attribute.String("event.type", env.Type)))
	defer span.End()
	if err := p.chaos.Apply(ctx, "worker/notify"); err != nil {
		span.RecordError(err)
		return err
	}
	select { // pretend network call
	case <-time.After(15 * time.Millisecond):
	case <-ctx.Done():
		return ctx.Err()
	}
	return nil
}

func boundedType(t string) string {
	switch t {
	case events.TypeAccountCreated, events.TypeLeadCreated, events.TypeLeadScored, events.TypeDealCreated, events.TypeDealStageChanged:
		return t
	}
	return "other" // never use attacker/producer-controlled strings as metric labels
}

// describe maps an event to a human summary. notify=true events produce a user notification.
func describe(e events.Envelope) (title, summary string, notify bool, err error) {
	switch e.Type {
	case events.TypeAccountCreated:
		var d events.AccountCreated
		if err = json.Unmarshal(e.Data, &d); err != nil {
			return
		}
		return "New account", fmt.Sprintf("Account %q was created", d.Name), false, nil
	case events.TypeLeadCreated:
		var d events.LeadCreated
		if err = json.Unmarshal(e.Data, &d); err != nil {
			return
		}
		return "New lead", fmt.Sprintf("Lead %s (%s) arrived from %s", d.Name, d.Company, d.Source), true, nil
	case events.TypeLeadScored:
		var d events.LeadScored
		if err = json.Unmarshal(e.Data, &d); err != nil {
			return
		}
		return "Lead scored", fmt.Sprintf("Lead scored %d (%s)", d.Score, d.Status), d.Score >= 80, nil
	case events.TypeDealCreated:
		var d events.DealCreated
		if err = json.Unmarshal(e.Data, &d); err != nil {
			return
		}
		return "New deal", fmt.Sprintf("Deal %q opened for $%.2f", d.Name, float64(d.AmountCents)/100), false, nil
	case events.TypeDealStageChanged:
		var d events.DealStageChanged
		if err = json.Unmarshal(e.Data, &d); err != nil {
			return
		}
		return "Deal moved", fmt.Sprintf("Deal %q moved %s -> %s", d.Name, d.From, d.To), d.To == "won" || d.To == "lost", nil
	}
	return "", "", false, nil
}
