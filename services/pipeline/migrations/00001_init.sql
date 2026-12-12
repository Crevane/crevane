-- +goose Up
CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE leads (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid NOT NULL,
    name       text NOT NULL,
    email      text NOT NULL,
    company    text NOT NULL DEFAULT '',
    source     text NOT NULL DEFAULT 'manual',
    status     text NOT NULL DEFAULT 'new' CHECK (status IN ('new','qualified','disqualified','converted')),
    score      int  CHECK (score BETWEEN 0 AND 100),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX leads_tenant_status_idx ON leads (tenant_id, status, created_at DESC);

CREATE TABLE deals (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   uuid NOT NULL,
    account_id  uuid NOT NULL,
    name        text NOT NULL,
    amount_cents bigint NOT NULL DEFAULT 0 CHECK (amount_cents >= 0),
    currency    text NOT NULL DEFAULT 'USD',
    stage       text NOT NULL DEFAULT 'prospecting'
                CHECK (stage IN ('prospecting','qualification','proposal','negotiation','won','lost')),
    close_date  date,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX deals_tenant_stage_idx ON deals (tenant_id, stage);
CREATE INDEX deals_account_idx ON deals (account_id);

CREATE TABLE deal_stage_history (
    id         bigserial PRIMARY KEY,
    deal_id    uuid NOT NULL REFERENCES deals (id) ON DELETE CASCADE,
    from_stage text,
    to_stage   text NOT NULL,
    changed_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX deal_stage_history_deal_idx ON deal_stage_history (deal_id, changed_at);

-- +goose Down
DROP TABLE deal_stage_history;
DROP TABLE deals;
DROP TABLE leads;
