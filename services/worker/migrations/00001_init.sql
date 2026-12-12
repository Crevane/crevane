-- +goose Up
-- Idempotency ledger: one row per (consumer, event id). Insert-or-ignore tells us if this delivery is a duplicate.
CREATE TABLE processed_events (
    consumer     text NOT NULL,
    event_id     text NOT NULL,
    processed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (consumer, event_id)
);

CREATE TABLE activities (
    id         bigserial PRIMARY KEY,
    tenant_id  uuid NOT NULL,
    event_id   text NOT NULL UNIQUE,
    type       text NOT NULL,
    subject    text NOT NULL,
    summary    text NOT NULL,
    occurred_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX activities_tenant_idx ON activities (tenant_id, occurred_at DESC);

CREATE TABLE notifications (
    id         bigserial PRIMARY KEY,
    tenant_id  uuid NOT NULL,
    event_id   text NOT NULL UNIQUE,
    title      text NOT NULL,
    body       text NOT NULL,
    read       boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX notifications_tenant_idx ON notifications (tenant_id, created_at DESC);

-- +goose Down
DROP TABLE notifications;
DROP TABLE activities;
DROP TABLE processed_events;
