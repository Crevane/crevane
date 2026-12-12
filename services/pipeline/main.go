// pipeline: leads and deals (kanban stages). Owns the "pipeline" database. Calls accounts to validate references.
package main

import (
	"context"
	"embed"
	"net/http"

	"github.com/crevane/crevane/internal/platform/app"
	"github.com/crevane/crevane/internal/platform/auth"
	"github.com/crevane/crevane/internal/platform/config"
	"github.com/crevane/crevane/internal/platform/db"
)

//go:embed migrations/*.sql
var migrations embed.FS

func main() {
	app.Run(app.Spec{
		Name:    "pipeline",
		NeedsDB: true,
		Build: func(ctx context.Context, d *app.Deps, mux *http.ServeMux) error {
			if err := db.Migrate(ctx, d.DB, migrations, "migrations", "goose_pipeline"); err != nil {
				return err
			}
			accountsURL := config.String("ACCOUNTS_URL", "http://accounts:8080")
			newAPI(&Store{db: d.DB}, accountsURL).routes(mux, d.Log, auth.Middleware(d.JWTSecret, d.Log))
			return nil
		},
	})
}
