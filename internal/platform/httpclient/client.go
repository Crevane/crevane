// Package httpclient is the outbound HTTP client used for service-to-service calls.
//
// Reliability: per-attempt timeout, bounded retries with exponential backoff + full jitter (idempotent methods
// only), and a circuit breaker per target so a failing dependency fails fast instead of piling up goroutines.
// Observability: otelhttp transport (client spans + http.client.request.duration, W3C trace context
// propagated), plus a breaker-state metric and retry counter.
package httpclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"time"

	"github.com/sony/gobreaker/v2"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

var ErrCircuitOpen = errors.New("circuit breaker open")

type Client struct {
	target  string
	hc      *http.Client
	cb      *gobreaker.CircuitBreaker[*http.Response]
	retries int
	timeout time.Duration
	retried metric.Int64Counter
}

type Options struct {
	Target         string // logical name of the dependency, used as metric attribute (e.g. "accounts")
	AttemptTimeout time.Duration
	MaxRetries     int
}

func New(o Options) *Client {
	if o.AttemptTimeout == 0 {
		o.AttemptTimeout = 2 * time.Second
	}
	m := otel.Meter("crevane.httpclient")
	retried, _ := m.Int64Counter("crevane.client.retries", metric.WithDescription("Outbound request retries"))
	stateGauge, _ := m.Int64ObservableGauge("crevane.client.circuit_breaker.state",
		metric.WithDescription("0=closed 1=half-open 2=open"))

	c := &Client{target: o.Target, retries: o.MaxRetries, timeout: o.AttemptTimeout, retried: retried}
	c.hc = &http.Client{Transport: otelhttp.NewTransport(http.DefaultTransport)}
	c.cb = gobreaker.NewCircuitBreaker[*http.Response](gobreaker.Settings{
		Name:        o.Target,
		MaxRequests: 3,
		Interval:    30 * time.Second,
		Timeout:     10 * time.Second,
		ReadyToTrip: func(c gobreaker.Counts) bool {
			return c.Requests >= 10 && float64(c.TotalFailures)/float64(c.Requests) >= 0.5
		},
	})
	_, _ = m.RegisterCallback(func(_ context.Context, obs metric.Observer) error {
		var v int64
		switch c.cb.State() {
		case gobreaker.StateHalfOpen:
			v = 1
		case gobreaker.StateOpen:
			v = 2
		}
		obs.ObserveInt64(stateGauge, v, metric.WithAttributes(attribute.String("target", o.Target)))
		return nil
	}, stateGauge)
	return c
}

// Do sends the request. The caller owns closing the response body.
func (c *Client) Do(ctx context.Context, req *http.Request, body []byte) (*http.Response, error) {
	idempotent := req.Method == http.MethodGet || req.Method == http.MethodHead
	attempts := 1
	if idempotent {
		attempts += c.retries
	}
	var lastErr error
	for i := 0; i < attempts; i++ {
		if i > 0 {
			c.retried.Add(ctx, 1, metric.WithAttributes(attribute.String("target", c.target)))
			backoff := time.Duration(rand.Int64N(int64(50*time.Millisecond) << i))
			select {
			case <-time.After(backoff):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		resp, err := c.attempt(ctx, req, body)
		if err == nil {
			return resp, nil
		}
		lastErr = err
		if errors.Is(err, ErrCircuitOpen) || ctx.Err() != nil {
			break
		}
	}
	return nil, lastErr
}

func (c *Client) attempt(ctx context.Context, req *http.Request, body []byte) (*http.Response, error) {
	actx, cancel := context.WithTimeout(ctx, c.timeout)
	r := req.Clone(actx)
	if body != nil {
		r.Body = io.NopCloser(bytesReader(body))
	}
	resp, err := c.cb.Execute(func() (*http.Response, error) {
		resp, err := c.hc.Do(r)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode >= 500 {
			return resp, fmt.Errorf("%s returned %d", c.target, resp.StatusCode) // counts as breaker failure
		}
		return resp, nil
	})
	if err != nil {
		cancel()
		if errors.Is(err, gobreaker.ErrOpenState) || errors.Is(err, gobreaker.ErrTooManyRequests) {
			return nil, fmt.Errorf("%s: %w", c.target, ErrCircuitOpen)
		}
		if resp != nil {
			_ = resp.Body.Close()
		}
		return nil, err
	}
	resp.Body = &cancelOnClose{ReadCloser: resp.Body, cancel: cancel}
	return resp, nil
}

type cancelOnClose struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (c *cancelOnClose) Close() error { defer c.cancel(); return c.ReadCloser.Close() }
