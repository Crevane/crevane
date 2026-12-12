// Package httpx is the shared HTTP server bootstrap: instrumentation, health endpoints, graceful shutdown.
package httpx

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

type Options struct {
	Name    string
	Addr    string
	Log     *slog.Logger
	Handler http.Handler // application routes
	// Ready checks gate /readyz (dependencies). /healthz is liveness only and never checks dependencies.
	Ready []func(context.Context) error
	// DrainDelay keeps serving after SIGTERM while /readyz fails, so endpoints are removed from load balancers
	// before connections stop being accepted.
	DrainDelay      time.Duration
	ShutdownTimeout time.Duration
	// WriteTimeout bounds a response; streaming (SSE) endpoints extend their own deadline with http.ResponseController.
	WriteTimeout time.Duration
	// Extra middlewares inside the tracing layer (e.g. chaos injection).
	Middleware []func(http.Handler) http.Handler
}

// Serve blocks until ctx is cancelled, then drains and shuts down gracefully.
func Serve(ctx context.Context, o Options) error {
	var draining atomic.Bool
	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	root.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if draining.Load() {
			http.Error(w, "draining", http.StatusServiceUnavailable)
			return
		}
		cctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		for _, check := range o.Ready {
			if err := check(cctx); err != nil {
				o.Log.WarnContext(r.Context(), "readiness check failed", "error", err.Error())
				http.Error(w, "not ready", http.StatusServiceUnavailable)
				return
			}
		}
		w.WriteHeader(http.StatusOK)
	})

	mws := append([]func(http.Handler) http.Handler{Recover(o.Log), AccessLog(o.Log)}, o.Middleware...)
	app := Chain(o.Handler, mws...)
	// Tracing is outermost so every log line and error recorded below carries the span context.
	// Inner middleware must not replace the request before the mux runs: otelhttp reads the matched
	// pattern (http.route) from the request it handed down.
	root.Handle("/", otelhttp.NewMiddleware(o.Name,
		otelhttp.WithSpanNameFormatter(func(op string, r *http.Request) string {
			if r.Pattern != "" {
				return r.Pattern
			}
			return r.Method
		}),
	)(app))

	writeTimeout := o.WriteTimeout
	if writeTimeout == 0 {
		writeTimeout = 30 * time.Second
	}
	srv := &http.Server{
		Addr:              o.Addr,
		Handler:           root,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       90 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		o.Log.Info("http server listening", "addr", o.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	o.Log.Info("shutdown requested, draining", "delay", o.DrainDelay.String())
	draining.Store(true)
	time.Sleep(o.DrainDelay)
	sctx, cancel := context.WithTimeout(context.Background(), max(o.ShutdownTimeout, time.Second))
	defer cancel()
	return srv.Shutdown(sctx)
}
