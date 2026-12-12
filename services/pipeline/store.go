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

type Lead struct {
	ID        uuid.UUID `json:"id" db:"id"`
	TenantID  uuid.UUID `json:"tenant_id" db:"tenant_id"`
	Name      string    `json:"name" db:"name"`
	Email     string    `json:"email" db:"email"`
	Company   string    `json:"company" db:"company"`
	Source    string    `json:"source" db:"source"`
	Status    string    `json:"status" db:"status"`
	Score     *int      `json:"score" db:"score"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
	UpdatedAt time.Time `json:"updated_at" db:"updated_at"`
}

type Deal struct {
	ID          uuid.UUID  `json:"id" db:"id"`
	TenantID    uuid.UUID  `json:"tenant_id" db:"tenant_id"`
	AccountID   uuid.UUID  `json:"account_id" db:"account_id"`
	Name        string     `json:"name" db:"name"`
	AmountCents int64      `json:"amount_cents" db:"amount_cents"`
	Currency    string     `json:"currency" db:"currency"`
	Stage       string     `json:"stage" db:"stage"`
	CloseDate   *time.Time `json:"close_date" db:"close_date"`
	CreatedAt   time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at" db:"updated_at"`
}

type StageSummary struct {
	Stage       string `json:"stage"`
	Count       int    `json:"count"`
	AmountCents int64  `json:"amount_cents"`
}

type Store struct{ db *pgxpool.Pool }

const leadCols = `id, tenant_id, name, email, company, source, status, score, created_at, updated_at`
const dealCols = `id, tenant_id, account_id, name, amount_cents, currency, stage, close_date, created_at, updated_at`

var validStages = map[string]bool{"prospecting": true, "qualification": true, "proposal": true, "negotiation": true, "won": true, "lost": true}

func mapErr(err error, what string) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.NotFound(what)
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && (pg.Code == "23514" || pg.Code == "23503") {
		return httpx.Invalid("value violates a constraint")
	}
	return err
}

func (s *Store) CreateLead(ctx context.Context, l Lead) (Lead, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Lead{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, _ := tx.Query(ctx, `INSERT INTO leads (tenant_id, name, email, company, source)
		VALUES ($1,$2,$3,$4,$5) RETURNING `+leadCols, l.TenantID, l.Name, l.Email, l.Company, l.Source)
	out, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[Lead])
	if err != nil {
		return out, mapErr(err, "lead")
	}
	if err := emit(ctx, tx, events.TopicLeads, events.TypeLeadCreated, out.TenantID, out.ID,
		events.LeadCreated{LeadID: out.ID.String(), Name: out.Name, Email: out.Email, Company: out.Company, Source: out.Source}); err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

// emit enqueues a domain event in the caller's transaction (transactional outbox).
func emit(ctx context.Context, tx pgx.Tx, topic, typ string, tenant, subject uuid.UUID, data any) error {
	ev, err := events.New("pipeline", typ, tenant.String(), subject.String(), data)
	if err != nil {
		return err
	}
	return outbox.Add(ctx, tx, topic, ev)
}

func (s *Store) ListLeads(ctx context.Context, tenant uuid.UUID, status string, p httpx.Page) ([]Lead, error) {
	rows, _ := s.db.Query(ctx, `SELECT `+leadCols+` FROM leads WHERE tenant_id=$1 AND ($2='' OR status=$2)
		ORDER BY created_at DESC LIMIT $3 OFFSET $4`, tenant, status, p.Limit, p.Offset)
	out, err := pgx.CollectRows(rows, pgx.RowToStructByName[Lead])
	if out == nil {
		out = []Lead{}
	}
	return out, err
}

func (s *Store) UpdateLeadScore(ctx context.Context, tenant, id uuid.UUID, score int, status string) (Lead, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Lead{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, _ := tx.Query(ctx, `UPDATE leads SET score=$3, status=CASE WHEN $4='' THEN status ELSE $4 END, updated_at=now()
		WHERE tenant_id=$1 AND id=$2 RETURNING `+leadCols, tenant, id, score, status)
	out, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[Lead])
	if err != nil {
		return out, mapErr(err, "lead")
	}
	if err := emit(ctx, tx, events.TopicLeads, events.TypeLeadScored, tenant, id,
		events.LeadScored{LeadID: id.String(), Score: score, Status: out.Status}); err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

func (s *Store) CreateDeal(ctx context.Context, d Deal) (Deal, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Deal{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, _ := tx.Query(ctx, `INSERT INTO deals (tenant_id, account_id, name, amount_cents, currency, close_date)
		VALUES ($1,$2,$3,$4,$5,$6) RETURNING `+dealCols, d.TenantID, d.AccountID, d.Name, d.AmountCents, d.Currency, d.CloseDate)
	out, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[Deal])
	if err != nil {
		return out, mapErr(err, "deal")
	}
	if _, err := tx.Exec(ctx, `INSERT INTO deal_stage_history (deal_id, from_stage, to_stage) VALUES ($1, NULL, $2)`, out.ID, out.Stage); err != nil {
		return out, err
	}
	if err := emit(ctx, tx, events.TopicDeals, events.TypeDealCreated, out.TenantID, out.ID,
		events.DealCreated{DealID: out.ID.String(), AccountID: out.AccountID.String(), Name: out.Name, AmountCents: out.AmountCents, Currency: out.Currency}); err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

func (s *Store) GetDeal(ctx context.Context, tenant, id uuid.UUID) (Deal, error) {
	rows, _ := s.db.Query(ctx, `SELECT `+dealCols+` FROM deals WHERE tenant_id=$1 AND id=$2`, tenant, id)
	out, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[Deal])
	return out, mapErr(err, "deal")
}

func (s *Store) ListDeals(ctx context.Context, tenant uuid.UUID, stage string, p httpx.Page) ([]Deal, error) {
	rows, _ := s.db.Query(ctx, `SELECT `+dealCols+` FROM deals WHERE tenant_id=$1 AND ($2='' OR stage=$2)
		ORDER BY updated_at DESC LIMIT $3 OFFSET $4`, tenant, stage, p.Limit, p.Offset)
	out, err := pgx.CollectRows(rows, pgx.RowToStructByName[Deal])
	if out == nil {
		out = []Deal{}
	}
	return out, err
}

// MoveStage changes stage and records history atomically; the row lock serialises concurrent moves of one deal.
func (s *Store) MoveStage(ctx context.Context, tenant, id uuid.UUID, to string) (Deal, string, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Deal{}, "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var from string
	if err := tx.QueryRow(ctx, `SELECT stage FROM deals WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, tenant, id).Scan(&from); err != nil {
		return Deal{}, "", mapErr(err, "deal")
	}
	if from == "won" || from == "lost" {
		return Deal{}, from, httpx.Conflict("deal is already closed (" + from + ")")
	}
	rows, _ := tx.Query(ctx, `UPDATE deals SET stage=$3, updated_at=now() WHERE tenant_id=$1 AND id=$2 RETURNING `+dealCols, tenant, id, to)
	out, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[Deal])
	if err != nil {
		return out, from, mapErr(err, "deal")
	}
	if _, err := tx.Exec(ctx, `INSERT INTO deal_stage_history (deal_id, from_stage, to_stage) VALUES ($1,$2,$3)`, id, from, to); err != nil {
		return out, from, err
	}
	if err := emit(ctx, tx, events.TopicDeals, events.TypeDealStageChanged, tenant, id,
		events.DealStageChanged{DealID: id.String(), AccountID: out.AccountID.String(), Name: out.Name, AmountCents: out.AmountCents, From: from, To: to}); err != nil {
		return out, from, err
	}
	return out, from, tx.Commit(ctx)
}

func (s *Store) Summary(ctx context.Context, tenant uuid.UUID) ([]StageSummary, error) {
	rows, _ := s.db.Query(ctx, `SELECT stage, count(*)::int AS count, COALESCE(sum(amount_cents),0)::bigint AS amount_cents
		FROM deals WHERE tenant_id=$1 GROUP BY stage ORDER BY stage`, tenant)
	out, err := pgx.CollectRows(rows, pgx.RowToStructByName[StageSummary])
	if out == nil {
		out = []StageSummary{}
	}
	return out, err
}
