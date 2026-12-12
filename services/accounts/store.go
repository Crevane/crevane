package main

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/crevane/crevane/internal/platform/events"
	"github.com/crevane/crevane/internal/platform/httpx"
	"github.com/crevane/crevane/internal/platform/outbox"
)

type Account struct {
	ID        uuid.UUID `json:"id" db:"id"`
	TenantID  uuid.UUID `json:"tenant_id" db:"tenant_id"`
	Name      string    `json:"name" db:"name"`
	Industry  string    `json:"industry" db:"industry"`
	Website   string    `json:"website" db:"website"`
	Size      int       `json:"size" db:"size"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
	UpdatedAt time.Time `json:"updated_at" db:"updated_at"`
}

type Contact struct {
	ID        uuid.UUID `json:"id" db:"id"`
	TenantID  uuid.UUID `json:"tenant_id" db:"tenant_id"`
	AccountID uuid.UUID `json:"account_id" db:"account_id"`
	Name      string    `json:"name" db:"name"`
	Email     string    `json:"email" db:"email"`
	Phone     string    `json:"phone" db:"phone"`
	Title     string    `json:"title" db:"title"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}

type Store struct{ db *pgxpool.Pool }

const accountCols = `id, tenant_id, name, industry, website, size, created_at, updated_at`
const contactCols = `id, tenant_id, account_id, name, email, phone, title, created_at`

// mapErr translates Postgres constraint violations into API errors; everything else stays internal.
func mapErr(err error, what string) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.NotFound(what)
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505":
			return httpx.Conflict(what + " already exists")
		case "23503":
			return httpx.Invalid("referenced record does not exist")
		case "23514":
			return httpx.Invalid("value violates a constraint")
		}
	}
	return err
}

func (s *Store) CreateAccount(ctx context.Context, a Account) (Account, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Account{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, _ := tx.Query(ctx, `INSERT INTO accounts (tenant_id, name, industry, website, size)
		VALUES ($1,$2,$3,$4,$5) RETURNING `+accountCols, a.TenantID, a.Name, a.Industry, a.Website, a.Size)
	out, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[Account])
	if err != nil {
		return out, mapErr(err, "account")
	}
	// Same transaction as the insert: the event exists if and only if the account does.
	ev, err := events.New("accounts", events.TypeAccountCreated, out.TenantID.String(), out.ID.String(),
		events.AccountCreated{AccountID: out.ID.String(), Name: out.Name, Industry: out.Industry})
	if err != nil {
		return out, err
	}
	if err := outbox.Add(ctx, tx, events.TopicAccounts, ev); err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

func (s *Store) GetAccount(ctx context.Context, tenant, id uuid.UUID) (Account, error) {
	rows, _ := s.db.Query(ctx, `SELECT `+accountCols+` FROM accounts WHERE tenant_id=$1 AND id=$2`, tenant, id)
	out, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[Account])
	return out, mapErr(err, "account")
}

func (s *Store) ListAccounts(ctx context.Context, tenant uuid.UUID, q string, p httpx.Page) ([]Account, error) {
	rows, _ := s.db.Query(ctx, `SELECT `+accountCols+` FROM accounts
		WHERE tenant_id=$1 AND ($2 = '' OR name ILIKE '%' || $2 || '%')
		ORDER BY created_at DESC LIMIT $3 OFFSET $4`, tenant, q, p.Limit, p.Offset)
	out, err := pgx.CollectRows(rows, pgx.RowToStructByName[Account])
	if out == nil {
		out = []Account{}
	}
	return out, err
}

func (s *Store) CountAccounts(ctx context.Context, tenant uuid.UUID) (int, error) {
	var n int
	err := s.db.QueryRow(ctx, `SELECT count(*) FROM accounts WHERE tenant_id=$1`, tenant).Scan(&n)
	return n, err
}

func (s *Store) UpdateAccount(ctx context.Context, a Account) (Account, error) {
	rows, _ := s.db.Query(ctx, `UPDATE accounts SET name=$3, industry=$4, website=$5, size=$6, updated_at=now()
		WHERE tenant_id=$1 AND id=$2 RETURNING `+accountCols, a.TenantID, a.ID, a.Name, a.Industry, a.Website, a.Size)
	out, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[Account])
	return out, mapErr(err, "account")
}

func (s *Store) DeleteAccount(ctx context.Context, tenant, id uuid.UUID) error {
	tag, err := s.db.Exec(ctx, `DELETE FROM accounts WHERE tenant_id=$1 AND id=$2`, tenant, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.NotFound("account")
	}
	return nil
}

func (s *Store) CreateContact(ctx context.Context, c Contact) (Contact, error) {
	// The tenant filter on the parent prevents attaching contacts to another tenant's account.
	rows, _ := s.db.Query(ctx, `INSERT INTO contacts (tenant_id, account_id, name, email, phone, title)
		SELECT $1, a.id, $3, $4, $5, $6 FROM accounts a WHERE a.id=$2 AND a.tenant_id=$1
		RETURNING `+contactCols, c.TenantID, c.AccountID, c.Name, c.Email, c.Phone, c.Title)
	out, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[Contact])
	if errors.Is(err, pgx.ErrNoRows) {
		return out, httpx.NotFound("account")
	}
	return out, mapErr(err, "contact")
}

func (s *Store) ListContacts(ctx context.Context, tenant, account uuid.UUID, p httpx.Page) ([]Contact, error) {
	rows, _ := s.db.Query(ctx, `SELECT `+contactCols+` FROM contacts WHERE tenant_id=$1 AND account_id=$2
		ORDER BY created_at DESC LIMIT $3 OFFSET $4`, tenant, account, p.Limit, p.Offset)
	out, err := pgx.CollectRows(rows, pgx.RowToStructByName[Contact])
	if out == nil {
		out = []Contact{}
	}
	return out, err
}
