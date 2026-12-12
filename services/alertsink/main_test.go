package main

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func post(t *testing.T, s *sink, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, httptest.NewRequest("POST", "/webhook", strings.NewReader(body)))
	return rec
}

func newTestSink() *sink {
	return newSink(slog.New(slog.NewTextHandler(io.Discard, nil)), "docs/runbooks")
}

func TestRunbookDerivedFromSLOLabelAndExplicitAnnotationWins(t *testing.T) {
	s := newTestSink()
	post(t, s, `{"alerts":[{"status":"firing","labels":{"alertname":"ErrorBudgetBurn","slo":"api-availability","severity":"critical"}},
		{"status":"firing","labels":{"alertname":"X"},"annotations":{"runbook_url":"https://example/rb"}}]}`)
	if got := s.ring[0].RunbookURL; got != "docs/runbooks/api-availability.md" {
		t.Fatalf("runbook = %q", got)
	}
	if got := s.ring[1].RunbookURL; got != "https://example/rb" {
		t.Fatalf("explicit annotation must win, got %q", got)
	}
}

func TestRingIsBoundedAndBadPayloadRejected(t *testing.T) {
	s := newTestSink()
	s.max = 3
	for i := 0; i < 10; i++ {
		post(t, s, `{"alerts":[{"status":"firing","labels":{"alertname":"A"}}]}`)
	}
	if len(s.ring) != 3 {
		t.Fatalf("ring size = %d", len(s.ring))
	}
	if code := post(t, s, `{not json`).Code; code != http.StatusBadRequest {
		t.Fatalf("bad payload code = %d", code)
	}
}
