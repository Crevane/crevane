// Package ratelimit is a Redis-backed fixed-window limiter shared across gateway replicas.
package ratelimit

import (
	"net/http"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/crevane/crevane/internal/platform/httpx"
)

// Middleware limits by key (e.g. tenant or client IP). If Redis is unavailable it fails OPEN (availability over
// strictness) and counts the failure, so a cache outage never becomes an API outage.
func Middleware(rdb *redis.Client, limit int, window time.Duration, key func(*http.Request) string) func(http.Handler) http.Handler {
	m := otel.Meter("crevane.ratelimit")
	decisions, _ := m.Int64Counter("crevane.ratelimit.decisions", metric.WithDescription("Rate limit decisions"))
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			k := "rl:" + key(r) + ":" + strconv.FormatInt(time.Now().Unix()/int64(window.Seconds()), 10)
			pipe := rdb.TxPipeline()
			incr := pipe.Incr(r.Context(), k)
			pipe.Expire(r.Context(), k, window)
			if _, err := pipe.Exec(r.Context()); err != nil {
				decisions.Add(r.Context(), 1, metric.WithAttributes(attribute.String("result", "error_fail_open")))
				next.ServeHTTP(w, r)
				return
			}
			if int(incr.Val()) > limit {
				decisions.Add(r.Context(), 1, metric.WithAttributes(attribute.String("result", "limited")))
				w.Header().Set("Retry-After", strconv.Itoa(int(window.Seconds())))
				httpx.WriteJSON(w, http.StatusTooManyRequests, &httpx.Error{Code: "rate_limited", Message: "too many requests"})
				return
			}
			decisions.Add(r.Context(), 1, metric.WithAttributes(attribute.String("result", "allowed")))
			next.ServeHTTP(w, r)
		})
	}
}
