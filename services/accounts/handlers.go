package main

import (
	"log/slog"
	"net/http"
	"net/mail"
	"strings"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"

	"github.com/crevane/crevane/internal/platform/auth"
	"github.com/crevane/crevane/internal/platform/httpx"
)

type API struct {
	store    *Store
	accounts metric.Int64Counter
}

func newAPI(s *Store) *API {
	c, _ := otel.Meter("crevane.accounts").Int64Counter("crevane.accounts.created", metric.WithDescription("Accounts created"))
	return &API{store: s, accounts: c}
}

func (a *API) routes(mux *http.ServeMux, log *slog.Logger, protect func(http.Handler) http.Handler) {
	h := func(f httpx.HandlerFunc) http.Handler { return protect(httpx.Handle(log, f)) }
	mux.Handle("POST /accounts", h(a.createAccount))
	mux.Handle("GET /accounts", h(a.listAccounts))
	mux.Handle("GET /accounts/count", h(a.countAccounts))
	mux.Handle("GET /accounts/{id}", h(a.getAccount))
	mux.Handle("PUT /accounts/{id}", h(a.updateAccount))
	mux.Handle("DELETE /accounts/{id}", h(a.deleteAccount))
	mux.Handle("POST /accounts/{id}/contacts", h(a.createContact))
	mux.Handle("GET /accounts/{id}/contacts", h(a.listContacts))
}

type accountReq struct {
	Name     string `json:"name"`
	Industry string `json:"industry"`
	Website  string `json:"website"`
	Size     int    `json:"size"`
}

func (r *accountReq) validate() error {
	r.Name = strings.TrimSpace(r.Name)
	if r.Name == "" || len(r.Name) > 200 {
		return httpx.Invalid("name is required (max 200 chars)")
	}
	if r.Size < 0 {
		return httpx.Invalid("size must be >= 0")
	}
	return nil
}

func tenantID(r *http.Request) (uuid.UUID, error) {
	t, err := auth.Tenant(r)
	if err != nil {
		return uuid.Nil, err
	}
	id, err := uuid.Parse(t)
	if err != nil {
		return uuid.Nil, httpx.Unauthorized("invalid tenant")
	}
	return id, nil
}

func (a *API) createAccount(w http.ResponseWriter, r *http.Request) error {
	tid, err := tenantID(r)
	if err != nil {
		return err
	}
	var req accountReq
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if err := req.validate(); err != nil {
		return err
	}
	out, err := a.store.CreateAccount(r.Context(), Account{TenantID: tid, Name: req.Name, Industry: req.Industry, Website: req.Website, Size: req.Size})
	if err != nil {
		return err
	}
	a.accounts.Add(r.Context(), 1)
	httpx.WriteJSON(w, http.StatusCreated, out)
	return nil
}

func (a *API) listAccounts(w http.ResponseWriter, r *http.Request) error {
	tid, err := tenantID(r)
	if err != nil {
		return err
	}
	p := httpx.PageFrom(r)
	items, err := a.store.ListAccounts(r.Context(), tid, r.URL.Query().Get("q"), p)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.List[Account]{Items: items, Limit: p.Limit, Offset: p.Offset})
	return nil
}

func (a *API) countAccounts(w http.ResponseWriter, r *http.Request) error {
	tid, err := tenantID(r)
	if err != nil {
		return err
	}
	n, err := a.store.CountAccounts(r.Context(), tid)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]int{"count": n})
	return nil
}

func (a *API) getAccount(w http.ResponseWriter, r *http.Request) error {
	tid, err := tenantID(r)
	if err != nil {
		return err
	}
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	out, err := a.store.GetAccount(r.Context(), tid, id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (a *API) updateAccount(w http.ResponseWriter, r *http.Request) error {
	tid, err := tenantID(r)
	if err != nil {
		return err
	}
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var req accountReq
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if err := req.validate(); err != nil {
		return err
	}
	out, err := a.store.UpdateAccount(r.Context(), Account{ID: id, TenantID: tid, Name: req.Name, Industry: req.Industry, Website: req.Website, Size: req.Size})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (a *API) deleteAccount(w http.ResponseWriter, r *http.Request) error {
	tid, err := tenantID(r)
	if err != nil {
		return err
	}
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	if err := a.store.DeleteAccount(r.Context(), tid, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type contactReq struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Phone string `json:"phone"`
	Title string `json:"title"`
}

func (a *API) createContact(w http.ResponseWriter, r *http.Request) error {
	tid, err := tenantID(r)
	if err != nil {
		return err
	}
	aid, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var req contactReq
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	req.Name = strings.TrimSpace(req.Name)
	if _, err := mail.ParseAddress(req.Email); err != nil || req.Name == "" {
		return httpx.Invalid("name and a valid email are required")
	}
	out, err := a.store.CreateContact(r.Context(), Contact{TenantID: tid, AccountID: aid, Name: req.Name, Email: strings.ToLower(req.Email), Phone: req.Phone, Title: req.Title})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
	return nil
}

func (a *API) listContacts(w http.ResponseWriter, r *http.Request) error {
	tid, err := tenantID(r)
	if err != nil {
		return err
	}
	aid, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	p := httpx.PageFrom(r)
	items, err := a.store.ListContacts(r.Context(), tid, aid, p)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.List[Contact]{Items: items, Limit: p.Limit, Offset: p.Offset})
	return nil
}
