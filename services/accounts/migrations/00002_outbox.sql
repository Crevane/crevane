-- +goose Up
CREATE TABLE outbox (
    id           bigserial PRIMARY KEY,
    topic        text  NOT NULL,
    key          text  NOT NULL,
    payload      jsonb NOT NULL,
    traceparent  text  NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now(),
    published_at timestamptz
);
CREATE INDEX outbox_unpublished_idx ON outbox (id) WHERE published_at IS NULL;

-- +goose Down
DROP TABLE outbox;
