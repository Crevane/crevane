package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"golang.org/x/crypto/bcrypt"

	"github.com/crevane/crevane/internal/platform/auth"
	"github.com/crevane/crevane/internal/platform/httpx"
)

type Auth struct {
	db     *pgxpool.Pool
	secret []byte
	ttl    time.Duration
	logins metric.Int64Counter
}

func newAuth(db *pgxpool.Pool, secret []byte) *Auth {
	c, _ := otel.Meter("crevane.gateway").Int64Counter("crevane.auth.logins", metric.WithDescription("Login attempts by result"))
	return &Auth{db: db, secret: secret, ttl: time.Hour, logins: c}
}

func (a *Auth) routes(mux *http.ServeMux, log *slog.Logger, limit func(http.Handler) http.Handler) {
	mux.Handle("POST /api/v1/auth/login", limit(httpx.Handle(log, a.login)))
	mux.Handle("POST /api/v1/auth/signup", limit(httpx.Handle(log, a.signup)))
}

type tokenResp struct {
	Token     string `json:"token"`
	ExpiresIn int    `json:"expires_in"`
	TenantID  string `json:"tenant_id"`
	UserID    string `json:"user_id"`
	Role      string `json:"role"`
	Name      string `json:"name"`
}

func (a *Auth) login(w http.ResponseWriter, r *http.Request) error {
	var req struct{ Email, Password string }
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	var id, tid uuid.UUID
	var hash, role, name string
	err := a.db.QueryRow(r.Context(), `SELECT id, tenant_id, password_hash, role, name FROM users WHERE lower(email)=lower($1)`, req.Email).
		Scan(&id, &tid, &hash, &role, &name)
	// Same error + a bcrypt comparison for unknown users avoids leaking which emails exist (timing and message).
	if errors.Is(err, pgx.ErrNoRows) {
		_ = bcrypt.CompareHashAndPassword([]byte("$2a$10$7EqJtq98hPqEX7fNZaFWoOhi5BIHm3b0SsJ5R0lqz7mHj1Hb3X7sK"), []byte(req.Password))
		a.logins.Add(r.Context(), 1, metric.WithAttributes(attribute.String("result", "unknown_user")))
		return httpx.Unauthorized("invalid credentials")
	}
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)) != nil {
		a.logins.Add(r.Context(), 1, metric.WithAttributes(attribute.String("result", "bad_password")))
		return httpx.Unauthorized("invalid credentials")
	}
	a.logins.Add(r.Context(), 1, metric.WithAttributes(attribute.String("result", "success")))
	return a.respond(w, id, tid, role, name, http.StatusOK)
}

func (a *Auth) signup(w http.ResponseWriter, r *http.Request) error {
	var req struct{ Company, Name, Email, Password string }
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if _, err := mail.ParseAddress(req.Email); err != nil || strings.TrimSpace(req.Company) == "" || strings.TrimSpace(req.Name) == "" || len(req.Password) < 8 {
		return httpx.Invalid("company, name, valid email and a password of at least 8 characters are required")
	}
	id, tid, err := a.createTenantAdmin(r.Context(), req.Company, req.Name, req.Email, req.Password)
	if err != nil {
		return err
	}
	return a.respond(w, id, tid, "admin", req.Name, http.StatusCreated)
}

func (a *Auth) createTenantAdmin(ctx context.Context, company, name, email, password string) (uid, tid uuid.UUID, err error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return
	}
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err = tx.QueryRow(ctx, `INSERT INTO tenants (name) VALUES ($1) RETURNING id`, strings.TrimSpace(company)).Scan(&tid); err != nil {
		return uid, tid, mapUnique(err)
	}
	if err = tx.QueryRow(ctx, `INSERT INTO users (tenant_id, email, name, role, password_hash) VALUES ($1,$2,$3,'admin',$4) RETURNING id`,
		tid, strings.ToLower(email), name, string(hash)).Scan(&uid); err != nil {
		return uid, tid, mapUnique(err)
	}
	err = tx.Commit(ctx)
	return
}

func mapUnique(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return httpx.Conflict("company or email already registered")
	}
	return err
}

func (a *Auth) respond(w http.ResponseWriter, uid, tid uuid.UUID, role, name string, status int) error {
	tok, err := auth.Issue(a.secret, uid.String(), tid.String(), role, a.ttl)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, status, tokenResp{Token: tok, ExpiresIn: int(a.ttl.Seconds()), TenantID: tid.String(), UserID: uid.String(), Role: role, Name: name})
	return nil
}

// seedDemo creates a demo tenant+admin once (idempotent) for local development.
func (a *Auth) seedDemo(ctx context.Context, log *slog.Logger) {
	_, _, err := a.createTenantAdmin(ctx, "Acme Corp", "Demo Admin", "demo@crevane.dev", "demo-password")
	var api *httpx.Error
	switch {
	case err == nil:
		log.Info("seeded demo tenant", "email", "demo@crevane.dev")
	case errors.As(err, &api) && api.Status == http.StatusConflict:
	default:
		log.Warn("demo seed failed", "error", err.Error())
	}
}
