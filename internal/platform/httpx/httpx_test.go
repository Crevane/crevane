package httpx

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func TestHandleMapsErrors(t *testing.T) {
	cases := map[string]struct {
		err  error
		want int
		body string
	}{
		"api error":      {NotFound("deal"), 404, "not_found"},
		"unknown hidden": {errors.New("pq: password authentication failed for user admin"), 500, "internal server error"},
	}
	for name, tc := range cases {
		rec := httptest.NewRecorder()
		Handle(quiet, func(http.ResponseWriter, *http.Request) error { return tc.err })(rec, httptest.NewRequest("GET", "/", nil))
		if rec.Code != tc.want || !strings.Contains(rec.Body.String(), tc.body) {
			t.Errorf("%s: got %d %s", name, rec.Code, rec.Body)
		}
		if strings.Contains(rec.Body.String(), "password") {
			t.Errorf("%s: internal error leaked to client", name)
		}
	}
}

func TestDecodeJSONStrict(t *testing.T) {
	var v struct{ A int }
	for name, body := range map[string]string{"unknown field": `{"A":1,"B":2}`, "empty": ``, "bad": `{`} {
		if err := DecodeJSON(httptest.NewRequest("POST", "/", strings.NewReader(body)), &v); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestPageBounds(t *testing.T) {
	p := PageFrom(httptest.NewRequest("GET", "/?limit=100000&offset=-5", nil))
	if p.Limit != 100 || p.Offset != 0 {
		t.Fatalf("got %+v", p)
	}
}

func TestRecoverTurnsPanicInto500(t *testing.T) {
	h := Recover(quiet)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != 500 {
		t.Fatalf("got %d", rec.Code)
	}
}
