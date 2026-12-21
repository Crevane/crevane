package kafka

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
)

// Run with a TLS listener and its CA: KAFKA_TLS_TEST_BROKER=localhost:19093 KAFKA_TLS_CA_FILE=/path/cert.pem go test ./internal/platform/kafka
// It proves the producer and consumer built by this package really negotiate TLS (skipped otherwise).
func TestTLSRoundTrip(t *testing.T) {
	broker := os.Getenv("KAFKA_TLS_TEST_BROKER")
	if broker == "" {
		t.Skip("KAFKA_TLS_TEST_BROKER not set")
	}
	t.Setenv("KAFKA_SECURITY", "tls")
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	p, err := NewProducer([]string{broker}, "tls-test")
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	topic := "tls-roundtrip-" + time.Now().Format("150405")
	if _, err := kadm.NewClient(p).CreateTopic(ctx, 1, 1, nil, topic); err != nil {
		t.Fatalf("create topic over TLS: %v", err)
	}
	if err := p.ProduceSync(ctx, &kgo.Record{Topic: topic, Value: []byte("hello")}).FirstErr(); err != nil {
		t.Fatalf("produce over TLS: %v", err)
	}

	got := make(chan string, 1)
	c, err := NewConsumer(ConsumerConfig{
		Brokers: []string{broker}, Group: "tls-test-" + topic, Topics: []string{topic}, ClientID: "tls-test-consumer",
		DLQTopic: topic + ".dlq", Log: slog.Default(),
		Handler: func(_ context.Context, r *kgo.Record) error { got <- string(r.Value); return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	go c.Run(ctx)
	select {
	case v := <-got:
		if v != "hello" {
			t.Fatalf("got %q", v)
		}
	case <-ctx.Done():
		t.Fatal("consumer received nothing over TLS")
	}
}

func TestPlaintextClientCannotTalkToTLSBroker(t *testing.T) {
	broker := os.Getenv("KAFKA_TLS_TEST_BROKER")
	if broker == "" {
		t.Skip("KAFKA_TLS_TEST_BROKER not set")
	}
	t.Setenv("KAFKA_SECURITY", "plaintext")
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	p, err := NewProducer([]string{broker}, "plain-test")
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if err := p.ProduceSync(ctx, &kgo.Record{Topic: "x", Value: []byte("v")}).FirstErr(); err == nil {
		t.Fatal("plaintext produce to a TLS listener unexpectedly succeeded")
	}
}
