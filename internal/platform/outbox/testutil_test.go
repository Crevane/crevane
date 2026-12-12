package outbox

import (
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)

func noopTracer() trace.Tracer { return otel.Tracer("test") }

func noopCounter(t *testing.T) metric.Int64Counter {
	c, err := otel.Meter("test").Int64Counter("c")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func noopHistogram(t *testing.T) metric.Float64Histogram {
	h, err := otel.Meter("test").Float64Histogram("h")
	if err != nil {
		t.Fatal(err)
	}
	return h
}
