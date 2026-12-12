-- +goose Up
CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE accounts (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid NOT NULL,
    name       text NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
    industry   text NOT NULL DEFAULT '',
    website    text NOT NULL DEFAULT '',
    size       int  NOT NULL DEFAULT 0 CHECK (size >= 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX accounts_tenant_name_uq ON accounts (tenant_id, lower(name));
CREATE INDEX accounts_tenant_created_idx ON accounts (tenant_id, created_at DESC);

CREATE TABLE contacts (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid NOT NULL,
    account_id uuid NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    name       text NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
    email      text NOT NULL,
    phone      text NOT NULL DEFAULT '',
    title      text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX contacts_account_idx ON contacts (account_id);
CREATE UNIQUE INDEX contacts_tenant_email_uq ON contacts (tenant_id, lower(email));

-- +goose Down
DROP TABLE contacts;
DROP TABLE accounts;
