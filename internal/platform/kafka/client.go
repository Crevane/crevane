// Package kafka provides instrumented franz-go clients, a resilient consumer runner and shared conventions.
package kafka

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/plugin/kotel"
)

func Brokers(def string) []string {
	v := os.Getenv("KAFKA_BROKERS")
	if v == "" {
		v = def
	}
	return strings.Split(v, ",")
}

// tracer is shared between hooks and manual process spans so group/client attributes are consistent.
func newKotel(group string) (*kotel.Kotel, *kotel.Tracer) {
	topts := []kotel.TracerOpt{}
	if group != "" {
		topts = append(topts, kotel.ConsumerGroup(group))
	}
	tracer := kotel.NewTracer(topts...)
	return kotel.NewKotel(kotel.WithTracer(tracer), kotel.WithMeter(kotel.NewMeter())), tracer
}

// NewProducer returns a client tuned for durability: idempotent producer, acks from all in-sync replicas, bounded
// retries. Produce spans are created by the kotel hook and carry the context set on the record.
func NewProducer(brokers []string, clientID string) (*kgo.Client, error) {
	k, _ := newKotel("")
	sec, err := SecurityOpts(context.Background())
	if err != nil {
		return nil, err
	}
	return kgo.NewClient(append(sec,
		kgo.SeedBrokers(brokers...),
		kgo.ClientID(clientID),
		kgo.WithHooks(k.Hooks()...),
		kgo.RequiredAcks(kgo.AllISRAcks()),
		kgo.ProducerLinger(5*time.Millisecond),
		kgo.ProduceRequestTimeout(10*time.Second),
		kgo.RecordDeliveryTimeout(15*time.Second),
		kgo.RecordRetries(5),
	)...)
}
