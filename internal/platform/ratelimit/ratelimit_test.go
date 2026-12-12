package ratelimit

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

var ok = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })

func TestLimitsAfterThreshold(t *testing.T) {
	mr := miniredis.RunT(t)
	h := Middleware(redis.NewClient(&redis.Options{Addr: mr.Addr()}), 3, time.Minute, func(*http.Request) string { return "k" })(ok)
	var codes []int
	for i := 0; i < 5; i++ {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
		codes = append(codes, rec.Code)
	}
	want := []int{200, 200, 200, 429, 429}
	for i := range want {
		if codes[i] != want[i] {
			t.Fatalf("got %v want %v", codes, want)
		}
	}
}

func TestFailsOpenWhenRedisDown(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr(), MaxRetries: -1, DialTimeout: 100 * time.Millisecond})
	mr.Close()
	rec := httptest.NewRecorder()
	Middleware(rdb, 1, time.Minute, func(*http.Request) string { return "k" })(ok).ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != 200 {
		t.Fatalf("limiter must fail open, got %d", rec.Code)
	}
}
