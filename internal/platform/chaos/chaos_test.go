package chaos

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func setup(enabled bool) (*Injector, http.Handler) {
	i := New(enabled)
	mux := http.NewServeMux()
	i.Routes(mux)
	mux.HandleFunc("GET /work", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })
	return i, i.Middleware(mux)
}

func do(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

func TestDisabledIsInert(t *testing.T) {
	_, h := setup(false)
	if c := do(h, "POST", "/internal/chaos", `{"error_rate":1}`).Code; c != 404 && c != 405 {
		t.Fatalf("control endpoint must not exist when disabled, got %d", c)
	}
	if c := do(h, "GET", "/work", "").Code; c != 200 {
		t.Fatalf("got %d", c)
	}
}

func TestErrorInjectionAndReset(t *testing.T) {
	_, h := setup(true)
	do(h, "POST", "/internal/chaos", `{"error_rate":1,"error_code":503}`)
	if c := do(h, "GET", "/work", "").Code; c != 503 {
		t.Fatalf("expected injected 503, got %d", c)
	}
	do(h, "POST", "/internal/chaos", `{}`) // clears the rule; control endpoint itself is never faulted
	if c := do(h, "GET", "/work", "").Code; c != 200 {
		t.Fatalf("expected recovery, got %d", c)
	}
}

func TestLatencyAndPathScope(t *testing.T) {
	_, h := setup(true)
	do(h, "POST", "/internal/chaos", `{"path_prefix":"/work","latency_ms":80}`)
	start := time.Now()
	do(h, "GET", "/work", "")
	if d := time.Since(start); d < 70*time.Millisecond {
		t.Fatalf("expected >=80ms latency, got %s", d)
	}
}
