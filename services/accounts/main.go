// accounts: companies and contacts. Owns the "accounts" database.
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
		Name:    "accounts",
		NeedsDB: true,
		Build: func(ctx context.Context, d *app.Deps, mux *http.ServeMux) error {
			if err := db.Migrate(ctx, d.DB, migrations, "migrations", "goose_accounts"); err != nil {
				return err
			}
			newAPI(&Store{db: d.DB}).routes(mux, d.Log, auth.Middleware(d.JWTSecret, d.Log))
			return nil
		},
	})
}
