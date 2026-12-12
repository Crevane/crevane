// gateway: public edge. Login/signup, JWT verification, Redis rate limiting, routing to backend services.
package main

import (
	"context"
	"embed"
	"net/http"
	"time"

	"github.com/crevane/crevane/internal/platform/app"
	"github.com/crevane/crevane/internal/platform/auth"
	"github.com/crevane/crevane/internal/platform/config"
	"github.com/crevane/crevane/internal/platform/db"
	"github.com/crevane/crevane/internal/platform/ratelimit"
)

//go:embed migrations/*.sql
var migrations embed.FS

func main() {
	app.Run(app.Spec{
		Name:       "gateway",
		NeedsDB:    true,
		NeedsRedis: true,
		Build: func(ctx context.Context, d *app.Deps, mux *http.ServeMux) error {
			if err := db.Migrate(ctx, d.DB, migrations, "migrations", "goose_gateway"); err != nil {
				return err
			}
			a := newAuth(d.DB, d.JWTSecret)
			if config.String("SEED_DEMO", "false") == "true" {
				a.seedDemo(ctx, d.Log)
			}

			ip := func(r *http.Request) string { return r.Header.Get("X-Forwarded-For") + "|" + r.RemoteAddr }
			authLimit := ratelimit.Middleware(d.Redis, config.Int("RATE_LIMIT_AUTH_PER_MIN", 20), time.Minute, ip)
			a.routes(mux, d.Log, authLimit)

			tenant := func(r *http.Request) string {
				if c, ok := auth.FromContext(r.Context()); ok {
					return "t:" + c.TenantID
				}
				return "anon"
			}
			apiLimit := ratelimit.Middleware(d.Redis, config.Int("RATE_LIMIT_API_PER_MIN", 600), time.Minute, tenant)
			protect := func(h http.Handler) http.Handler { return auth.Middleware(d.JWTSecret, d.Log)(apiLimit(h)) }

			backends := map[string]string{
				"accounts": config.String("ACCOUNTS_URL", "http://accounts:8080"),
				"pipeline": config.String("PIPELINE_URL", "http://pipeline:8080"),
				"catalog":  config.String("CATALOG_URL", "http://catalog:8080"),
				"worker":   config.String("WORKER_URL", "http://worker:8080"),
				"ai":       config.String("AI_URL", "http://ai-orchestrator:8080"),
			}
			routes := map[string]string{
				"/api/v1/accounts": "accounts", "/api/v1/leads": "pipeline", "/api/v1/deals": "pipeline",
				"/api/v1/pipeline": "pipeline", "/api/v1/products": "catalog", "/api/v1/quotes": "catalog",
				"/api/v1/activities": "worker", "/api/v1/notifications": "worker", "/api/v1/ai": "ai",
			}
			for prefix, svc := range routes {
				h := protect(upstream(d.Log, backends[svc]))
				mux.Handle(prefix, h)
				mux.Handle(prefix+"/", h)
			}
			return nil
		},
	})
}
