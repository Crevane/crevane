package main

import (
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/crevane/crevane/internal/platform/httpx"
)

// upstream builds a reverse proxy to one backend. The otelhttp transport creates a client span per upstream call and
// injects traceparent, so a single trace spans browser -> gateway -> service -> database.
func upstream(log *slog.Logger, target string) http.Handler {
	u, err := url.Parse(target)
	if err != nil {
		panic(err)
	}
	rp := &httputil.ReverseProxy{
		FlushInterval: -1, // flush immediately: required for SSE (AI chat streaming)
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(u)
			r.Out.URL.Path = strings.TrimPrefix(r.In.URL.Path, "/api/v1")
			r.Out.URL.RawPath = ""
			r.SetXForwarded()
		},
		Transport: otelhttp.NewTransport(&http.Transport{
			MaxIdleConnsPerHost: 50, IdleConnTimeout: 90 * time.Second, ResponseHeaderTimeout: 10 * time.Second,
		}),
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			span := trace.SpanFromContext(r.Context())
			span.RecordError(err)
			span.SetStatus(codes.Error, "upstream failure")
			log.ErrorContext(r.Context(), "upstream error", "target", target, "error", err.Error())
			httpx.WriteJSON(w, http.StatusBadGateway, &httpx.Error{Code: "bad_gateway", Message: "upstream unavailable"})
		},
	}
	return rp
}
