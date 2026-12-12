// alertsink: a tiny Alertmanager webhook receiver for local development and drills.
//
// Every alert becomes one structured JSON log line (so alerts are searchable in Loki next to the telemetry that caused them),
// a counter metric, and an entry in a bounded in-memory ring served at GET /alerts. It also attaches a runbook link derived
// from the `slo` label. On AWS this component is replaced by an Alertmanager receiver for Slack/PagerDuty; nothing else changes.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

type Alert struct {
	Status      string            `json:"status"`
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
	StartsAt    time.Time         `json:"startsAt"`
	EndsAt      time.Time         `json:"endsAt"`
}

type payload struct {
	Receiver string  `json:"receiver"`
	Status   string  `json:"status"`
	Alerts   []Alert `json:"alerts"`
}

type record struct {
	ReceivedAt time.Time `json:"received_at"`
	Alert
	RunbookURL string `json:"runbook_url,omitempty"`
}

type sink struct {
	mu      sync.Mutex
	ring    []record
	max     int
	counts  map[string]int // key: status|severity — bounded: status in {firing,resolved}, severity in a small set
	log     *slog.Logger
	runbook string
}

func (s *sink) runbookFor(a Alert) string {
	if u := a.Annotations["runbook_url"]; u != "" {
		return u
	}
	if slo := a.Labels["slo"]; slo != "" {
		return fmt.Sprintf("%s/%s.md", s.runbook, slo)
	}
	return ""
}

func (s *sink) handleWebhook(w http.ResponseWriter, r *http.Request) {
	var p payload
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&p); err != nil {
		http.Error(w, "bad payload", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range p.Alerts {
		rb := s.runbookFor(a)
		sev := a.Labels["severity"]
		if sev == "" {
			sev = "none"
		}
		s.counts[a.Status+"|"+sev]++
		s.ring = append(s.ring, record{ReceivedAt: time.Now().UTC(), Alert: a, RunbookURL: rb})
		if len(s.ring) > s.max {
			s.ring = s.ring[len(s.ring)-s.max:]
		}
		level := slog.LevelWarn
		if a.Status == "resolved" {
			level = slog.LevelInfo
		}
		s.log.Log(r.Context(), level, "alert "+a.Status, "alertname", a.Labels["alertname"], "severity", sev, "slo", a.Labels["slo"],
			"service", a.Labels["service"], "summary", a.Annotations["summary"], "runbook", rb, "starts_at", a.StartsAt)
	}
	w.WriteHeader(http.StatusOK)
}

func (s *sink) handleList(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.ring)
}

func (s *sink) handleMetrics(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	fmt.Fprintln(w, "# HELP alertsink_alerts_received_total Alerts received from Alertmanager.\n# TYPE alertsink_alerts_received_total counter")
	for k, v := range s.counts {
		var status, sev string
		for i := range k {
			if k[i] == '|' {
				status, sev = k[:i], k[i+1:]
				break
			}
		}
		fmt.Fprintf(w, "alertsink_alerts_received_total{status=%q,severity=%q} %d\n", status, sev, v)
	}
}

func newSink(log *slog.Logger, runbook string) *sink {
	return &sink{max: 200, counts: map[string]int{}, log: log, runbook: runbook}
}

func (s *sink) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /webhook", s.handleWebhook)
	mux.HandleFunc("GET /alerts", s.handleList)
	mux.HandleFunc("GET /metrics", s.handleMetrics)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	return mux
}

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "alertsink")
	runbook := os.Getenv("RUNBOOK_BASE_URL")
	if runbook == "" {
		runbook = "docs/runbooks"
	}
	s := newSink(log, runbook)
	srv := &http.Server{Addr: ":8080", Handler: s.routes(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	log.Info("alertsink listening", "addr", srv.Addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("server failed", "error", err.Error())
		os.Exit(1)
	}
}
