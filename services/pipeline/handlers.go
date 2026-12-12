package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/crevane/crevane/internal/platform/auth"
	"github.com/crevane/crevane/internal/platform/httpclient"
	"github.com/crevane/crevane/internal/platform/httpx"
)

type API struct {
	store       *Store
	accounts    *httpclient.Client
	accountsURL string
	dealsMoved  metric.Int64Counter
	pipelineAmt metric.Int64Counter
}

func newAPI(s *Store, accountsURL string) *API {
	m := otel.Meter("crevane.pipeline")
	moved, _ := m.Int64Counter("crevane.deals.stage_transitions", metric.WithDescription("Deal stage transitions"))
	amt, _ := m.Int64Counter("crevane.deals.won_amount_cents", metric.WithDescription("Revenue from won deals"), metric.WithUnit("{cent}"))
	return &API{store: s, accountsURL: accountsURL, dealsMoved: moved, pipelineAmt: amt,
		accounts: httpclient.New(httpclient.Options{Target: "accounts", AttemptTimeout: 2 * time.Second, MaxRetries: 2})}
}

func (a *API) routes(mux *http.ServeMux, log *slog.Logger, protect func(http.Handler) http.Handler) {
	h := func(f httpx.HandlerFunc) http.Handler { return protect(httpx.Handle(log, f)) }
	mux.Handle("POST /leads", h(a.createLead))
	mux.Handle("GET /leads", h(a.listLeads))
	mux.Handle("PUT /leads/{id}/score", h(a.scoreLead))
	mux.Handle("POST /deals", h(a.createDeal))
	mux.Handle("GET /deals", h(a.listDeals))
	mux.Handle("GET /deals/{id}", h(a.getDeal))
	mux.Handle("PUT /deals/{id}/stage", h(a.moveStage))
	mux.Handle("GET /pipeline/summary", h(a.summary))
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

type leadReq struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Company string `json:"company"`
	Source  string `json:"source"`
}

func (a *API) createLead(w http.ResponseWriter, r *http.Request) error {
	tid, err := tenantID(r)
	if err != nil {
		return err
	}
	var req leadReq
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	req.Name = strings.TrimSpace(req.Name)
	if _, e := mail.ParseAddress(req.Email); e != nil || req.Name == "" {
		return httpx.Invalid("name and a valid email are required")
	}
	if req.Source == "" {
		req.Source = "manual"
	}
	out, err := a.store.CreateLead(r.Context(), Lead{TenantID: tid, Name: req.Name, Email: strings.ToLower(req.Email), Company: req.Company, Source: req.Source})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
	return nil
}

func (a *API) listLeads(w http.ResponseWriter, r *http.Request) error {
	tid, err := tenantID(r)
	if err != nil {
		return err
	}
	p := httpx.PageFrom(r)
	items, err := a.store.ListLeads(r.Context(), tid, r.URL.Query().Get("status"), p)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.List[Lead]{Items: items, Limit: p.Limit, Offset: p.Offset})
	return nil
}

func (a *API) scoreLead(w http.ResponseWriter, r *http.Request) error {
	tid, err := tenantID(r)
	if err != nil {
		return err
	}
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var req struct {
		Score  int    `json:"score"`
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if req.Score < 0 || req.Score > 100 {
		return httpx.Invalid("score must be 0..100")
	}
	out, err := a.store.UpdateLeadScore(r.Context(), tid, id, req.Score, req.Status)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

type dealReq struct {
	AccountID   uuid.UUID  `json:"account_id"`
	Name        string     `json:"name"`
	AmountCents int64      `json:"amount_cents"`
	Currency    string     `json:"currency"`
	CloseDate   *time.Time `json:"close_date"`
}

// accountExists makes a traced, retried, circuit-broken call to the accounts service, forwarding the caller's JWT.
func (a *API) accountExists(ctx context.Context, bearer string, id uuid.UUID) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/accounts/%s", a.accountsURL, id), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", bearer)
	resp, err := a.accounts.Do(ctx, req, nil)
	if err != nil {
		return httpx.Unavailable("accounts service unavailable")
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusNotFound:
		return httpx.Invalid("account does not exist")
	default:
		return httpx.Unavailable(fmt.Sprintf("accounts service returned %d", resp.StatusCode))
	}
}

func (a *API) createDeal(w http.ResponseWriter, r *http.Request) error {
	tid, err := tenantID(r)
	if err != nil {
		return err
	}
	var req dealReq
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || req.AmountCents < 0 || req.AccountID == uuid.Nil {
		return httpx.Invalid("account_id, name and a non-negative amount_cents are required")
	}
	if req.Currency == "" {
		req.Currency = "USD"
	}
	if err := a.accountExists(r.Context(), r.Header.Get("Authorization"), req.AccountID); err != nil {
		return err
	}
	out, err := a.store.CreateDeal(r.Context(), Deal{TenantID: tid, AccountID: req.AccountID, Name: req.Name, AmountCents: req.AmountCents, Currency: req.Currency, CloseDate: req.CloseDate})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
	return nil
}

func (a *API) listDeals(w http.ResponseWriter, r *http.Request) error {
	tid, err := tenantID(r)
	if err != nil {
		return err
	}
	p := httpx.PageFrom(r)
	items, err := a.store.ListDeals(r.Context(), tid, r.URL.Query().Get("stage"), p)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.List[Deal]{Items: items, Limit: p.Limit, Offset: p.Offset})
	return nil
}

func (a *API) getDeal(w http.ResponseWriter, r *http.Request) error {
	tid, err := tenantID(r)
	if err != nil {
		return err
	}
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	out, err := a.store.GetDeal(r.Context(), tid, id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (a *API) moveStage(w http.ResponseWriter, r *http.Request) error {
	tid, err := tenantID(r)
	if err != nil {
		return err
	}
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var req struct {
		Stage string `json:"stage"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if !validStages[req.Stage] {
		return httpx.Invalid("stage must be one of prospecting, qualification, proposal, negotiation, won, lost")
	}
	out, from, err := a.store.MoveStage(r.Context(), tid, id, req.Stage)
	if err != nil {
		return err
	}
	// Bounded attribute values (6 stages) keep metric cardinality safe.
	a.dealsMoved.Add(r.Context(), 1, metric.WithAttributes(attribute.String("from", from), attribute.String("to", req.Stage)))
	if req.Stage == "won" {
		a.pipelineAmt.Add(r.Context(), out.AmountCents)
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (a *API) summary(w http.ResponseWriter, r *http.Request) error {
	tid, err := tenantID(r)
	if err != nil {
		return err
	}
	out, err := a.store.Summary(r.Context(), tid)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"stages": out})
	return nil
}
