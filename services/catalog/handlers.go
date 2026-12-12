package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/crevane/crevane/internal/platform/auth"
	"github.com/crevane/crevane/internal/platform/httpx"
)

type API struct {
	store    *Store
	rdb      *redis.Client
	cacheOps metric.Int64Counter
	quotes   metric.Int64Counter
	quoteVal metric.Int64Histogram
}

func newAPI(s *Store, rdb *redis.Client) *API {
	m := otel.Meter("crevane.catalog")
	ops, _ := m.Int64Counter("crevane.cache.requests", metric.WithDescription("Cache lookups by result (hit/miss/error)"))
	q, _ := m.Int64Counter("crevane.quotes.created", metric.WithDescription("Quotes created"))
	qv, _ := m.Int64Histogram("crevane.quotes.value_cents", metric.WithDescription("Quote totals"), metric.WithExplicitBucketBoundaries(1e4, 1e5, 5e5, 1e6, 5e6, 1e7))
	return &API{store: s, rdb: rdb, cacheOps: ops, quotes: q, quoteVal: qv}
}

func (a *API) routes(mux *http.ServeMux, log *slog.Logger, protect func(http.Handler) http.Handler) {
	h := func(f httpx.HandlerFunc) http.Handler { return protect(httpx.Handle(log, f)) }
	mux.Handle("POST /products", h(a.createProduct))
	mux.Handle("GET /products", h(a.listProducts))
	mux.Handle("GET /products/{id}", h(a.getProduct))
	mux.Handle("PUT /products/{id}/price", h(a.updatePrice))
	mux.Handle("POST /quotes", h(a.createQuote))
	mux.Handle("GET /quotes/{id}", h(a.getQuote))
	mux.Handle("PUT /quotes/{id}/status", h(a.setQuoteStatus))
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

func productKey(tenant, id uuid.UUID) string { return fmt.Sprintf("product:%s:%s", tenant, id) }

func (a *API) createProduct(w http.ResponseWriter, r *http.Request) error {
	tid, err := tenantID(r)
	if err != nil {
		return err
	}
	var req struct {
		SKU         string `json:"sku"`
		Name        string `json:"name"`
		Description string `json:"description"`
		PriceCents  int64  `json:"price_cents"`
		Currency    string `json:"currency"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if strings.TrimSpace(req.SKU) == "" || strings.TrimSpace(req.Name) == "" || req.PriceCents < 0 {
		return httpx.Invalid("sku, name and non-negative price_cents are required")
	}
	if req.Currency == "" {
		req.Currency = "USD"
	}
	out, err := a.store.CreateProduct(r.Context(), Product{TenantID: tid, SKU: req.SKU, Name: req.Name, Description: req.Description, PriceCents: req.PriceCents, Currency: req.Currency})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
	return nil
}

func (a *API) listProducts(w http.ResponseWriter, r *http.Request) error {
	tid, err := tenantID(r)
	if err != nil {
		return err
	}
	p := httpx.PageFrom(r)
	items, err := a.store.ListProducts(r.Context(), tid, p)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.List[Product]{Items: items, Limit: p.Limit, Offset: p.Offset})
	return nil
}

// getProduct is cache-aside: Redis first, Postgres on miss, then populate. Redis failures degrade to the DB
// (counted as result=error) rather than failing the request.
func (a *API) getProduct(w http.ResponseWriter, r *http.Request) error {
	tid, err := tenantID(r)
	if err != nil {
		return err
	}
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	ctx := r.Context()
	key := productKey(tid, id)
	res := func(v string) {
		a.cacheOps.Add(ctx, 1, metric.WithAttributes(attribute.String("cache", "product"), attribute.String("result", v)))
	}

	switch raw, err := a.rdb.Get(ctx, key).Bytes(); {
	case err == nil:
		res("hit")
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Cache", "hit")
		_, _ = w.Write(raw)
		return nil
	case errors.Is(err, redis.Nil):
		res("miss")
	default:
		res("error")
	}
	p, err := a.store.GetProduct(ctx, tid, id)
	if err != nil {
		return err
	}
	if raw, err := json.Marshal(p); err == nil {
		_ = a.rdb.Set(ctx, key, raw, 5*time.Minute).Err()
	}
	w.Header().Set("X-Cache", "miss")
	httpx.WriteJSON(w, http.StatusOK, p)
	return nil
}

func (a *API) updatePrice(w http.ResponseWriter, r *http.Request) error {
	tid, err := tenantID(r)
	if err != nil {
		return err
	}
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var req struct {
		PriceCents int64 `json:"price_cents"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if req.PriceCents < 0 {
		return httpx.Invalid("price_cents must be >= 0")
	}
	out, err := a.store.UpdatePrice(r.Context(), tid, id, req.PriceCents)
	if err != nil {
		return err
	}
	_ = a.rdb.Del(r.Context(), productKey(tid, id)).Err() // invalidate
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (a *API) createQuote(w http.ResponseWriter, r *http.Request) error {
	tid, err := tenantID(r)
	if err != nil {
		return err
	}
	var req struct {
		AccountID uuid.UUID  `json:"account_id"`
		DealID    *uuid.UUID `json:"deal_id"`
		Items     []struct {
			ProductID uuid.UUID `json:"product_id"`
			Quantity  int       `json:"quantity"`
		} `json:"items"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	if req.AccountID == uuid.Nil || len(req.Items) == 0 || len(req.Items) > 100 {
		return httpx.Invalid("account_id and 1-100 items are required")
	}
	lines := make([]QuoteLine, 0, len(req.Items))
	for _, it := range req.Items {
		if it.Quantity <= 0 || it.Quantity > 100000 {
			return httpx.Invalid("quantity must be 1..100000")
		}
		lines = append(lines, QuoteLine{ProductID: it.ProductID, Quantity: it.Quantity})
	}
	q, err := a.store.CreateQuote(r.Context(), tid, req.AccountID, req.DealID, lines)
	if err != nil {
		return err
	}
	a.quotes.Add(r.Context(), 1)
	a.quoteVal.Record(r.Context(), q.TotalCents)
	httpx.WriteJSON(w, http.StatusCreated, q)
	return nil
}

func (a *API) getQuote(w http.ResponseWriter, r *http.Request) error {
	tid, err := tenantID(r)
	if err != nil {
		return err
	}
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	q, err := a.store.GetQuote(r.Context(), tid, id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, q)
	return nil
}

func (a *API) setQuoteStatus(w http.ResponseWriter, r *http.Request) error {
	tid, err := tenantID(r)
	if err != nil {
		return err
	}
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	switch req.Status {
	case "draft", "sent", "accepted", "rejected":
	default:
		return httpx.Invalid("status must be draft, sent, accepted or rejected")
	}
	if err := a.store.SetQuoteStatus(r.Context(), tid, id, req.Status); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
