-- +goose Up
CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE products (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   uuid NOT NULL,
    sku         text NOT NULL,
    name        text NOT NULL,
    description text NOT NULL DEFAULT '',
    price_cents bigint NOT NULL CHECK (price_cents >= 0),
    currency    text NOT NULL DEFAULT 'USD',
    active      boolean NOT NULL DEFAULT true,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX products_tenant_sku_uq ON products (tenant_id, sku);

CREATE TABLE quotes (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   uuid NOT NULL,
    deal_id     uuid,
    account_id  uuid NOT NULL,
    status      text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','sent','accepted','rejected')),
    total_cents bigint NOT NULL DEFAULT 0,
    currency    text NOT NULL DEFAULT 'USD',
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX quotes_tenant_idx ON quotes (tenant_id, created_at DESC);

CREATE TABLE quote_items (
    id               bigserial PRIMARY KEY,
    quote_id         uuid NOT NULL REFERENCES quotes (id) ON DELETE CASCADE,
    product_id       uuid NOT NULL REFERENCES products (id),
    quantity         int NOT NULL CHECK (quantity > 0),
    unit_price_cents bigint NOT NULL,
    line_total_cents bigint NOT NULL
);
CREATE INDEX quote_items_quote_idx ON quote_items (quote_id);

-- +goose Down
DROP TABLE quote_items;
DROP TABLE quotes;
DROP TABLE products;
