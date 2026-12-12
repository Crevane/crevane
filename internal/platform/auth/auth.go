// Package auth issues and verifies HS256 JWTs. Services trust the gateway-forwarded token and re-verify it
// (defence in depth); user identity travels as claims and is also added to spans as non-PII ids.
package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/crevane/crevane/internal/platform/httpx"
)

type Claims struct {
	TenantID string `json:"tid"`
	Role     string `json:"role"`
	jwt.RegisteredClaims
}

type ctxKey struct{}

func FromContext(ctx context.Context) (*Claims, bool) {
	c, ok := ctx.Value(ctxKey{}).(*Claims)
	return c, ok
}

func Issue(secret []byte, userID, tenantID, role string, ttl time.Duration) (string, error) {
	now := time.Now()
	c := Claims{TenantID: tenantID, Role: role, RegisteredClaims: jwt.RegisteredClaims{
		Subject: userID, Issuer: "crevane", IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
	}}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(secret)
}

func Parse(secret []byte, token string) (*Claims, error) {
	c := &Claims{}
	_, err := jwt.ParseWithClaims(token, c, func(*jwt.Token) (any, error) { return secret, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer("crevane"), jwt.WithExpirationRequired())
	if err != nil {
		return nil, err
	}
	return c, nil
}

// Middleware requires a valid Bearer token and stores claims in the context.
func Middleware(secret []byte, log interface {
	WarnContext(context.Context, string, ...any)
}) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := r.Header.Get("Authorization")
			tok, ok := strings.CutPrefix(h, "Bearer ")
			if !ok || tok == "" {
				httpx.WriteJSON(w, http.StatusUnauthorized, httpx.Unauthorized("missing bearer token"))
				return
			}
			claims, err := Parse(secret, tok)
			if err != nil {
				log.WarnContext(r.Context(), "token rejected", "reason", errors.Unwrap(err))
				httpx.WriteJSON(w, http.StatusUnauthorized, httpx.Unauthorized("invalid token"))
				return
			}
			trace.SpanFromContext(r.Context()).SetAttributes(
				attribute.String("enduser.id", claims.Subject), attribute.String("tenant.id", claims.TenantID))
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, claims)))
		})
	}
}

// Tenant returns the authenticated tenant id; every query is scoped by it (multi-tenancy).
func Tenant(r *http.Request) (string, error) {
	c, ok := FromContext(r.Context())
	if !ok {
		return "", httpx.Unauthorized("not authenticated")
	}
	return c.TenantID, nil
}
