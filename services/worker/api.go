package main

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/crevane/crevane/internal/platform/auth"
	"github.com/crevane/crevane/internal/platform/httpx"
)

type Activity struct {
	Type       string    `json:"type"`
	Subject    string    `json:"subject"`
	Summary    string    `json:"summary"`
	OccurredAt time.Time `json:"occurred_at"`
}

type Notification struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Read      bool      `json:"read"`
	CreatedAt time.Time `json:"created_at"`
}

func routes(mux *http.ServeMux, log *slog.Logger, db *pgxpool.Pool, protect func(http.Handler) http.Handler) {
	h := func(f httpx.HandlerFunc) http.Handler { return protect(httpx.Handle(log, f)) }
	mux.Handle("GET /activities", h(func(w http.ResponseWriter, r *http.Request) error {
		tid, err := auth.Tenant(r)
		if err != nil {
			return err
		}
		p := httpx.PageFrom(r)
		rows, _ := db.Query(r.Context(), `SELECT type, subject, summary, occurred_at FROM activities WHERE tenant_id=$1
			ORDER BY occurred_at DESC LIMIT $2 OFFSET $3`, tid, p.Limit, p.Offset)
		items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Activity])
		if err != nil {
			return err
		}
		if items == nil {
			items = []Activity{}
		}
		httpx.WriteJSON(w, http.StatusOK, httpx.List[Activity]{Items: items, Limit: p.Limit, Offset: p.Offset})
		return nil
	}))
	mux.Handle("GET /notifications", h(func(w http.ResponseWriter, r *http.Request) error {
		tid, err := auth.Tenant(r)
		if err != nil {
			return err
		}
		p := httpx.PageFrom(r)
		rows, _ := db.Query(r.Context(), `SELECT id, title, body, read, created_at FROM notifications WHERE tenant_id=$1
			ORDER BY created_at DESC LIMIT $2 OFFSET $3`, tid, p.Limit, p.Offset)
		items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Notification])
		if err != nil {
			return err
		}
		if items == nil {
			items = []Notification{}
		}
		httpx.WriteJSON(w, http.StatusOK, httpx.List[Notification]{Items: items, Limit: p.Limit, Offset: p.Offset})
		return nil
	}))
}
