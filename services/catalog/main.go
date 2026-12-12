// catalog: products (Redis cache-aside) and quotes. Owns the "catalog" database.
package main

import (
	"context"
	"embed"
	"net/http"

	"github.com/crevane/crevane/internal/platform/app"
	"github.com/crevane/crevane/internal/platform/auth"
	"github.com/crevane/crevane/internal/platform/db"
)

//go:embed migrations/*.sql
var migrations embed.FS

func main() {
	app.Run(app.Spec{
		Name:       "catalog",
		NeedsDB:    true,
		NeedsRedis: true,
		Build: func(ctx context.Context, d *app.Deps, mux *http.ServeMux) error {
			if err := db.Migrate(ctx, d.DB, migrations, "migrations", "goose_catalog"); err != nil {
				return err
			}
			newAPI(&Store{db: d.DB}, d.Redis).routes(mux, d.Log, auth.Middleware(d.JWTSecret, d.Log))
			return nil
		},
	})
}
