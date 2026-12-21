package kafka

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/crevane/crevane/internal/platform/events"
)

// ErrPermanent marks a failure that retrying cannot fix; the record goes straight to the DLQ.
var ErrPermanent = errors.New("permanent processing failure")

// Handler processes one record. Return nil on success, ErrPermanent (wrapped) for poison messages, any other error to retry.
// Handlers MUST be idempotent: delivery is at-least-once.
type Handler func(ctx context.Context, rec *kgo.Record) error

type ConsumerConfig struct {
	Brokers    []string
	Group      string
	Topics     []string
	ClientID   string
	Workers    int           // max partitions processed concurrently (a partition is always processed in order)
	MaxRetries int           // transient retries before the record is dead-lettered
	Backoff    time.Duration // base for exponential backoff with jitter
	DLQTopic   string
	Log        *slog.Logger
	Handler    Handler
}

type Consumer struct {
	cfg      ConsumerConfig
	cl       *kgo.Client
	producer *kgo.Client
	tracer   trace.Tracer

	inflight atomic.Int64
	records  metric.Int64Counter
	duration metric.Float64Histogram
	retries  metric.Int64Counter
	dlq      metric.Int64Counter
	e2e      metric.Float64Histogram
}

func NewConsumer(cfg ConsumerConfig) (*Consumer, error) {
	if cfg.Workers <= 0 {
		cfg.Workers = 4
	}
	if cfg.Backoff == 0 {
		cfg.Backoff = 200 * time.Millisecond
	}
	k, tr := newKotel(cfg.Group)
	sec, err := SecurityOpts(context.Background())
	if err != nil {
		return nil, err
	}
	cl, err := kgo.NewClient(append(sec,
		kgo.SeedBrokers(cfg.Brokers...),
		kgo.ClientID(cfg.ClientID),
		kgo.ConsumerGroup(cfg.Group),
		kgo.ConsumeTopics(cfg.Topics...),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.DisableAutoCommit(),
		kgo.BlockRebalanceOnPoll(),
		kgo.WithHooks(k.Hooks()...),
		kgo.FetchMaxWait(time.Second),
	)...)
	if err != nil {
		return nil, err
	}
	pr, err := NewProducer(cfg.Brokers, cfg.ClientID+"-dlq")
	if err != nil {
		cl.Close()
		return nil, err
	}
	m := otel.Meter("crevane.kafka.consumer")
	c := &Consumer{cfg: cfg, cl: cl, producer: pr, tracer: otel.Tracer("crevane.kafka.consumer")}
	_ = tr
	c.records, _ = m.Int64Counter("crevane.consumer.records", metric.WithDescription("Records handled, by result (ok|retry_exhausted|permanent|skipped)"))
	c.duration, _ = m.Float64Histogram("crevane.consumer.process_duration", metric.WithUnit("s"), metric.WithDescription("Handler time per record"),
		metric.WithExplicitBucketBoundaries(0.005, 0.01, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10))
	c.retries, _ = m.Int64Counter("crevane.consumer.retries", metric.WithDescription("Handler retries"))
	c.dlq, _ = m.Int64Counter("crevane.consumer.dead_lettered", metric.WithDescription("Records sent to the DLQ"))
	c.e2e, _ = m.Float64Histogram("crevane.consumer.event_age", metric.WithUnit("s"), metric.WithDescription("Age of an event when processing starts (event time -> now): the user-visible freshness SLI"),
		metric.WithExplicitBucketBoundaries(0.05, 0.1, 0.5, 1, 5, 15, 60, 300))
	infl, _ := m.Int64ObservableGauge("crevane.consumer.inflight", metric.WithDescription("Partitions being processed right now (worker saturation)"))
	lag, _ := m.Int64ObservableGauge("crevane.consumer.lag", metric.WithDescription("Records behind the log end, per topic partition (committed offsets vs end offsets)"))
	_, _ = m.RegisterCallback(func(ctx context.Context, o metric.Observer) error {
		o.ObserveInt64(infl, c.inflight.Load())
		c.observeLag(ctx, o, lag)
		return nil
	}, infl, lag)
	return c, nil
}

func (c *Consumer) observeLag(ctx context.Context, o metric.Observer, g metric.Int64ObservableGauge) {
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	lags, err := kadm.NewClient(c.cl).Lag(cctx, c.cfg.Group)
	if err != nil {
		return
	}
	lags.Each(func(l kadm.DescribedGroupLag) {
		for t, parts := range l.Lag {
			for p, ml := range parts {
				o.ObserveInt64(g, ml.Lag, metric.WithAttributes(attribute.String("topic", t), attribute.Int("partition", int(p)), attribute.String("group", c.cfg.Group)))
			}
		}
	})
}

// Run blocks until ctx is cancelled. On shutdown it finishes in-flight records and commits before returning.
func (c *Consumer) Run(ctx context.Context) {
	defer c.cl.Close()
	defer c.producer.Close()
	sem := make(chan struct{}, c.cfg.Workers)
	for ctx.Err() == nil {
		fetches := c.cl.PollFetches(ctx)
		if fetches.IsClientClosed() {
			return
		}
		fetches.EachError(func(t string, p int32, err error) {
			if !errors.Is(err, context.Canceled) {
				c.cfg.Log.Error("fetch error", "topic", t, "partition", p, "error", err.Error())
			}
		})
		var wg sync.WaitGroup
		fetches.EachPartition(func(p kgo.FetchTopicPartition) {
			if len(p.Records) == 0 {
				return
			}
			wg.Add(1)
			sem <- struct{}{}
			go func() {
				defer wg.Done()
				defer func() { <-sem }()
				c.inflight.Add(1)
				defer c.inflight.Add(-1)
				for _, r := range p.Records { // strictly in order within a partition
					c.handle(ctx, r)
				}
			}()
		})
		wg.Wait()
		// Commit only after every record in this poll was processed or dead-lettered: at-least-once, no loss.
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		if err := c.cl.CommitUncommittedOffsets(cctx); err != nil {
			c.cfg.Log.Error("offset commit failed", "error", err.Error())
		}
		cancel()
		c.cl.AllowRebalance()
	}
}

func (c *Consumer) handle(ctx context.Context, r *kgo.Record) {
	// Trace context was extracted from the record headers by the kafka hook (r.Context): this span is a child of the
	// producer's trace, giving one trace from the original HTTP request through Kafka to this handler.
	pctx, span := c.tracer.Start(r.Context, r.Topic+" process", trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(attribute.String("messaging.system", "kafka"), attribute.String("messaging.destination.name", r.Topic),
			attribute.Int64("messaging.kafka.partition", int64(r.Partition)), attribute.Int64("messaging.kafka.offset", r.Offset),
			attribute.String("messaging.consumer.group.name", c.cfg.Group)))
	defer span.End()
	log := c.cfg.Log.With("topic", r.Topic, "partition", r.Partition, "offset", r.Offset)
	attr := func(res string) metric.MeasurementOption {
		return metric.WithAttributes(attribute.String("topic", r.Topic), attribute.String("group", c.cfg.Group), attribute.String("result", res))
	}
	if env, err := events.Decode(r.Value); err == nil {
		c.e2e.Record(pctx, time.Since(env.Time).Seconds(), metric.WithAttributes(attribute.String("topic", r.Topic), attribute.String("group", c.cfg.Group)))
		span.SetAttributes(attribute.String("event.type", env.Type), attribute.String("tenant.id", env.TenantID))
	}

	var err error
	for attempt := 0; ; attempt++ {
		start := time.Now()
		err = c.cfg.Handler(pctx, r)
		c.duration.Record(pctx, time.Since(start).Seconds(), metric.WithAttributes(attribute.String("topic", r.Topic), attribute.String("group", c.cfg.Group)))
		if err == nil {
			c.records.Add(pctx, 1, attr("ok"))
			return
		}
		if errors.Is(err, ErrPermanent) || errors.Is(err, events.ErrInvalid) || attempt >= c.cfg.MaxRetries {
			break
		}
		c.retries.Add(pctx, 1, attr("retry"))
		span.AddEvent("retry", trace.WithAttributes(attribute.Int("attempt", attempt+1), attribute.String("error", err.Error())))
		backoff := c.cfg.Backoff << attempt
		select {
		case <-time.After(backoff/2 + time.Duration(rand.Int64N(int64(backoff/2)+1))):
		case <-ctx.Done():
			return // shutting down mid-retry: do NOT commit this record; it will be redelivered
		}
	}
	span.RecordError(err)
	span.SetStatus(codes.Error, "dead-lettered")
	res := "retry_exhausted"
	if errors.Is(err, ErrPermanent) || errors.Is(err, events.ErrInvalid) {
		res = "permanent"
	}
	c.records.Add(pctx, 1, attr(res))
	log.ErrorContext(pctx, "record dead-lettered", "reason", err.Error(), "result", res)
	c.deadLetter(pctx, r, err)
}

func (c *Consumer) deadLetter(ctx context.Context, r *kgo.Record, cause error) {
	if c.cfg.DLQTopic == "" {
		return
	}
	hdrs := append([]kgo.RecordHeader{}, r.Headers...)
	hdrs = append(hdrs,
		kgo.RecordHeader{Key: "dlq.error", Value: []byte(cause.Error())},
		kgo.RecordHeader{Key: "dlq.source_topic", Value: []byte(r.Topic)},
		kgo.RecordHeader{Key: "dlq.consumer_group", Value: []byte(c.cfg.Group)})
	rec := &kgo.Record{Topic: c.cfg.DLQTopic, Key: r.Key, Value: r.Value, Headers: hdrs, Context: ctx}
	if err := c.producer.ProduceSync(ctx, rec).FirstErr(); err != nil {
		// If we cannot dead-letter, panic-free fallback is to log loudly: dropping silently would lose data.
		c.cfg.Log.ErrorContext(ctx, "DLQ publish failed; record is lost from the pipeline", "error", err.Error())
		return
	}
	c.dlq.Add(ctx, 1, metric.WithAttributes(attribute.String("topic", r.Topic), attribute.String("group", c.cfg.Group)))
}
