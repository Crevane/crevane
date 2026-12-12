package main

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/crevane/crevane/internal/platform/httpx"
)

type Product struct {
	ID          uuid.UUID `json:"id" db:"id"`
	TenantID    uuid.UUID `json:"tenant_id" db:"tenant_id"`
	SKU         string    `json:"sku" db:"sku"`
	Name        string    `json:"name" db:"name"`
	Description string    `json:"description" db:"description"`
	PriceCents  int64     `json:"price_cents" db:"price_cents"`
	Currency    string    `json:"currency" db:"currency"`
	Active      bool      `json:"active" db:"active"`
	CreatedAt   time.Time `json:"created_at" db:"created_at"`
}

type QuoteItem struct {
	ProductID      uuid.UUID `json:"product_id"`
	Quantity       int       `json:"quantity"`
	UnitPriceCents int64     `json:"unit_price_cents"`
	LineTotalCents int64     `json:"line_total_cents"`
}

type Quote struct {
	ID         uuid.UUID   `json:"id"`
	TenantID   uuid.UUID   `json:"tenant_id"`
	DealID     *uuid.UUID  `json:"deal_id"`
	AccountID  uuid.UUID   `json:"account_id"`
	Status     string      `json:"status"`
	TotalCents int64       `json:"total_cents"`
	Currency   string      `json:"currency"`
	CreatedAt  time.Time   `json:"created_at"`
	Items      []QuoteItem `json:"items"`
}

type Store struct{ db *pgxpool.Pool }

const productCols = `id, tenant_id, sku, name, description, price_cents, currency, active, created_at`

func mapErr(err error, what string) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.NotFound(what)
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505":
			return httpx.Conflict(what + " already exists")
		case "23503", "23514":
			return httpx.Invalid("value violates a constraint")
		}
	}
	return err
}

func (s *Store) CreateProduct(ctx context.Context, p Product) (Product, error) {
	rows, _ := s.db.Query(ctx, `INSERT INTO products (tenant_id, sku, name, description, price_cents, currency)
		VALUES ($1,$2,$3,$4,$5,$6) RETURNING `+productCols, p.TenantID, p.SKU, p.Name, p.Description, p.PriceCents, p.Currency)
	out, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[Product])
	return out, mapErr(err, "product")
}

func (s *Store) GetProduct(ctx context.Context, tenant, id uuid.UUID) (Product, error) {
	rows, _ := s.db.Query(ctx, `SELECT `+productCols+` FROM products WHERE tenant_id=$1 AND id=$2`, tenant, id)
	out, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[Product])
	return out, mapErr(err, "product")
}

func (s *Store) ListProducts(ctx context.Context, tenant uuid.UUID, p httpx.Page) ([]Product, error) {
	rows, _ := s.db.Query(ctx, `SELECT `+productCols+` FROM products WHERE tenant_id=$1 AND active
		ORDER BY name LIMIT $2 OFFSET $3`, tenant, p.Limit, p.Offset)
	out, err := pgx.CollectRows(rows, pgx.RowToStructByName[Product])
	if out == nil {
		out = []Product{}
	}
	return out, err
}

func (s *Store) UpdatePrice(ctx context.Context, tenant, id uuid.UUID, price int64) (Product, error) {
	rows, _ := s.db.Query(ctx, `UPDATE products SET price_cents=$3 WHERE tenant_id=$1 AND id=$2 RETURNING `+productCols, tenant, id, price)
	out, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[Product])
	return out, mapErr(err, "product")
}

type QuoteLine struct {
	ProductID uuid.UUID
	Quantity  int
}

// CreateQuote prices each line from the authoritative product table inside one transaction (never trusts client prices).
func (s *Store) CreateQuote(ctx context.Context, tenant, account uuid.UUID, deal *uuid.UUID, lines []QuoteLine) (Quote, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Quote{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := Quote{TenantID: tenant, AccountID: account, DealID: deal, Currency: "USD", Items: []QuoteItem{}}
	if err := tx.QueryRow(ctx, `INSERT INTO quotes (tenant_id, account_id, deal_id) VALUES ($1,$2,$3) RETURNING id, status, created_at`,
		tenant, account, deal).Scan(&q.ID, &q.Status, &q.CreatedAt); err != nil {
		return q, err
	}
	for _, l := range lines {
		var price int64
		if err := tx.QueryRow(ctx, `SELECT price_cents FROM products WHERE tenant_id=$1 AND id=$2 AND active`, tenant, l.ProductID).Scan(&price); err != nil {
			return q, mapErr(err, "product")
		}
		it := QuoteItem{ProductID: l.ProductID, Quantity: l.Quantity, UnitPriceCents: price, LineTotalCents: price * int64(l.Quantity)}
		if _, err := tx.Exec(ctx, `INSERT INTO quote_items (quote_id, product_id, quantity, unit_price_cents, line_total_cents) VALUES ($1,$2,$3,$4,$5)`,
			q.ID, it.ProductID, it.Quantity, it.UnitPriceCents, it.LineTotalCents); err != nil {
			return q, mapErr(err, "quote item")
		}
		q.Items = append(q.Items, it)
		q.TotalCents += it.LineTotalCents
	}
	if _, err := tx.Exec(ctx, `UPDATE quotes SET total_cents=$2 WHERE id=$1`, q.ID, q.TotalCents); err != nil {
		return q, err
	}
	return q, tx.Commit(ctx)
}

func (s *Store) GetQuote(ctx context.Context, tenant, id uuid.UUID) (Quote, error) {
	q := Quote{Items: []QuoteItem{}}
	err := s.db.QueryRow(ctx, `SELECT id, tenant_id, deal_id, account_id, status, total_cents, currency, created_at
		FROM quotes WHERE tenant_id=$1 AND id=$2`, tenant, id).Scan(&q.ID, &q.TenantID, &q.DealID, &q.AccountID, &q.Status, &q.TotalCents, &q.Currency, &q.CreatedAt)
	if err != nil {
		return q, mapErr(err, "quote")
	}
	rows, _ := s.db.Query(ctx, `SELECT product_id, quantity, unit_price_cents, line_total_cents FROM quote_items WHERE quote_id=$1 ORDER BY id`, id)
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (QuoteItem, error) {
		var it QuoteItem
		return it, r.Scan(&it.ProductID, &it.Quantity, &it.UnitPriceCents, &it.LineTotalCents)
	})
	if items != nil {
		q.Items = items
	}
	return q, err
}

func (s *Store) SetQuoteStatus(ctx context.Context, tenant, id uuid.UUID, status string) error {
	tag, err := s.db.Exec(ctx, `UPDATE quotes SET status=$3 WHERE tenant_id=$1 AND id=$2`, tenant, id, status)
	if err != nil {
		return mapErr(err, "quote")
	}
	if tag.RowsAffected() == 0 {
		return httpx.NotFound("quote")
	}
	return nil
}
