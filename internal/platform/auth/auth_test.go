package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type slogDiscard struct{}

func (slogDiscard) WarnContext(context.Context, string, ...any) {}

func TestIssueParseRoundTrip(t *testing.T) {
	secret := []byte("s3cret")
	tok, err := Issue(secret, "u1", "t1", "admin", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	c, err := Parse(secret, tok)
	if err != nil || c.Subject != "u1" || c.TenantID != "t1" || c.Role != "admin" {
		t.Fatalf("unexpected claims %+v err=%v", c, err)
	}
}

func TestParseRejects(t *testing.T) {
	secret := []byte("s3cret")
	expired, _ := Issue(secret, "u", "t", "member", -time.Minute)
	wrongKey, _ := Issue([]byte("other"), "u", "t", "member", time.Minute)
	none, _ := jwt.NewWithClaims(jwt.SigningMethodNone, Claims{}).SignedString(jwt.UnsafeAllowNoneSignatureType)
	for name, tok := range map[string]string{"expired": expired, "wrong key": wrongKey, "alg none": none, "garbage": "x.y.z"} {
		if _, err := Parse(secret, tok); err == nil {
			t.Errorf("%s: expected rejection", name)
		}
	}
}

func TestMiddleware(t *testing.T) {
	secret := []byte("s3cret")
	good, _ := Issue(secret, "u1", "t1", "member", time.Minute)
	var gotTenant string
	h := Middleware(secret, slogDiscard{})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTenant, _ = Tenant(r)
	}))
	for _, tc := range []struct {
		header string
		want   int
	}{{"", 401}, {"Bearer bad", 401}, {"Basic abc", 401}, {"Bearer " + good, 200}} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/", nil)
		if tc.header != "" {
			req.Header.Set("Authorization", tc.header)
		}
		h.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("header %q: got %d want %d", tc.header, rec.Code, tc.want)
		}
	}
	if gotTenant != "t1" {
		t.Errorf("tenant not propagated, got %q", gotTenant)
	}
}
