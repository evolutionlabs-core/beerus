-- +goose Up
ALTER TABLE businesses ADD COLUMN IF NOT EXISTS webhook_url text CHECK (webhook_url <> '');

CREATE TABLE IF NOT EXISTS business_webhooks (
    seq bigint GENERATED ALWAYS AS IDENTITY,
    id text PRIMARY KEY,
    business_id text NOT NULL REFERENCES businesses (id),
    event text NOT NULL CHECK (event IN ('transfer.credited', 'transfer.succeeded', 'transfer.failed')),
    body jsonb NOT NULL,
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'delivered', 'failed')),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    next_at timestamptz NOT NULL,
    last_status integer NOT NULL DEFAULT 0,
    last_error text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS business_webhooks_seq ON business_webhooks (seq);
CREATE INDEX IF NOT EXISTS business_webhooks_due ON business_webhooks (next_at, id) WHERE status = 'pending';

-- +goose Down
DROP TABLE IF EXISTS business_webhooks;
ALTER TABLE businesses DROP COLUMN IF EXISTS webhook_url;
