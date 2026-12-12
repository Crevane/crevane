package outbox

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/crevane/crevane/internal/platform/events"
)

// Run with: OUTBOX_TEST_DATABASE_URL=postgres://... go test ./internal/platform/outbox  (skipped otherwise)
func testDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("OUTBOX_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("OUTBOX_TEST_DATABASE_URL not set")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	ctx := context.Background()
	for _, q := range []string{`DROP TABLE IF EXISTS outbox`, Migration} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	return pool
}

type fakeProducer struct {
	mu   sync.Mutex
	sent []*kgo.Record
	fail bool
}

func (f *fakeProducer) ProduceSync(_ context.Context, rs ...*kgo.Record) kgo.ProduceResults {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return kgo.ProduceResults{{Err: errors.New("broker down")}}
	}
	f.sent = append(f.sent, rs...)
	out := make(kgo.ProduceResults, len(rs))
	for i, r := range rs {
		out[i] = kgo.ProduceResult{Record: r}
	}
	return out
}

func addEvent(t *testing.T, pool *pgxpool.Pool, commit bool) {
	t.Helper()
	ctx := context.Background()
	tx, _ := pool.Begin(ctx)
	ev, _ := events.New("t", events.TypeAccountCreated, "tenant", "subj", map[string]string{"a": "b"})
	if err := Add(ctx, tx, events.TopicAccounts, ev); err != nil {
		t.Fatal(err)
	}
	if commit {
		_ = tx.Commit(ctx)
	} else {
		_ = tx.Rollback(ctx)
	}
}

func newRelay(pool *pgxpool.Pool, p Producer) *Relay {
	return &Relay{DB: pool, Producer: p, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Batch: 10}
}

func TestRolledBackTransactionPublishesNothing(t *testing.T) {
	pool := testDB(t)
	addEvent(t, pool, false)
	fp := &fakeProducer{}
	n, err := newRelay(pool, fp).publishBatch(context.Background(), noopTracer(), noopCounter(t), noopHistogram(t))
	if err != nil || n != 0 || len(fp.sent) != 0 {
		t.Fatalf("rolled-back event leaked: n=%d err=%v sent=%d", n, err, len(fp.sent))
	}
}

func TestCommittedEventPublishedOnceAndMarked(t *testing.T) {
	pool := testDB(t)
	addEvent(t, pool, true)
	fp := &fakeProducer{}
	r := newRelay(pool, fp)
	for i := 0; i < 2; i++ {
		if _, err := r.publishBatch(context.Background(), noopTracer(), noopCounter(t), noopHistogram(t)); err != nil {
			t.Fatal(err)
		}
	}
	if len(fp.sent) != 1 || fp.sent[0].Topic != events.TopicAccounts || string(fp.sent[0].Key) != "subj" {
		t.Fatalf("unexpected sends: %+v", fp.sent)
	}
}

func TestBrokerFailureKeepsEventForRetry(t *testing.T) {
	pool := testDB(t)
	addEvent(t, pool, true)
	fp := &fakeProducer{fail: true}
	r := newRelay(pool, fp)
	if _, err := r.publishBatch(context.Background(), noopTracer(), noopCounter(t), noopHistogram(t)); err == nil {
		t.Fatal("expected publish error")
	}
	fp.fail = false
	deadline := time.Now().Add(time.Second)
	for len(fp.sent) == 0 && time.Now().Before(deadline) {
		_, _ = r.publishBatch(context.Background(), noopTracer(), noopCounter(t), noopHistogram(t))
	}
	if len(fp.sent) != 1 {
		t.Fatal("event was lost after a broker failure")
	}
}
