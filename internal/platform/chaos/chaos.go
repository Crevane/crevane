// Package chaos injects faults into a running service for incident drills. Disabled unless CHAOS_ENABLED=true.
// Rules are set at runtime (POST /internal/chaos) so drills need no redeploy, and every injected fault is
// counted in a metric and tagged on the span so responders can (and must) discover it from telemetry.
package chaos

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)

type Rule struct {
	// PathPrefix limits the rule to matching request paths ("" = all, except health/chaos endpoints).
	PathPrefix string  `json:"path_prefix"`
	LatencyMs  int     `json:"latency_ms"`
	ErrorRate  float64 `json:"error_rate"` // 0..1
	ErrorCode  int     `json:"error_code"` // default 500
}

type Injector struct {
	enabled bool
	rule    atomic.Pointer[Rule]
	injects metric.Int64Counter
}

func New(enabled bool) *Injector {
	c, _ := otel.Meter("crevane.chaos").Int64Counter("chaos.injected", metric.WithDescription("Faults injected by the chaos middleware"))
	return &Injector{enabled: enabled, injects: c}
}

// Routes registers the control endpoint (no-op when chaos is disabled).
func (i *Injector) Routes(mux *http.ServeMux) {
	if !i.enabled {
		return
	}
	mux.HandleFunc("POST /internal/chaos", func(w http.ResponseWriter, r *http.Request) {
		var rule Rule
		if err := json.NewDecoder(r.Body).Decode(&rule); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if rule.LatencyMs == 0 && rule.ErrorRate == 0 {
			i.rule.Store(nil)
		} else {
			i.rule.Store(&rule)
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func (i *Injector) Middleware(next http.Handler) http.Handler {
	if !i.enabled {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rule := i.rule.Load()
		if rule == nil || strings.HasPrefix(r.URL.Path, "/internal/chaos") || !strings.HasPrefix(r.URL.Path, rule.PathPrefix) {
			next.ServeHTTP(w, r)
			return
		}
		span := trace.SpanFromContext(r.Context())
		if rule.LatencyMs > 0 {
			span.SetAttributes(attribute.Bool("chaos.latency", true))
			i.injects.Add(r.Context(), 1, metric.WithAttributes(attribute.String("kind", "latency")))
			select {
			case <-time.After(time.Duration(rule.LatencyMs) * time.Millisecond):
			case <-r.Context().Done():
				return
			}
		}
		if rule.ErrorRate > 0 && rand.Float64() < rule.ErrorRate {
			code := rule.ErrorCode
			if code == 0 {
				code = http.StatusInternalServerError
			}
			span.SetAttributes(attribute.Bool("chaos.error", true))
			i.injects.Add(r.Context(), 1, metric.WithAttributes(attribute.String("kind", "error")))
			http.Error(w, "chaos: injected failure", code)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ErrInjected is returned by Apply when an error fault fires.
var ErrInjected = errors.New("chaos: injected failure")

// Apply injects the active fault into non-HTTP code paths (e.g. a Kafka consumer calling a downstream). The scope
// (like "worker/notify") is matched against the rule's path_prefix, so one control endpoint drives both HTTP and
// background faults. It sleeps for the configured latency and may return ErrInjected.
func (i *Injector) Apply(ctx context.Context, scope string) error {
	if !i.enabled {
		return nil
	}
	rule := i.rule.Load()
	if rule == nil || !strings.HasPrefix(scope, rule.PathPrefix) {
		return nil
	}
	span := trace.SpanFromContext(ctx)
	if rule.LatencyMs > 0 {
		span.SetAttributes(attribute.Bool("chaos.latency", true))
		i.injects.Add(ctx, 1, metric.WithAttributes(attribute.String("kind", "latency")))
		select {
		case <-time.After(time.Duration(rule.LatencyMs) * time.Millisecond):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if rule.ErrorRate > 0 && rand.Float64() < rule.ErrorRate {
		span.SetAttributes(attribute.Bool("chaos.error", true))
		i.injects.Add(ctx, 1, metric.WithAttributes(attribute.String("kind", "error")))
		return ErrInjected
	}
	return nil
}
