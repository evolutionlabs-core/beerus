-- +goose Up
CREATE TABLE IF NOT EXISTS virtual_accounts (
    business_id text NOT NULL REFERENCES businesses (id),
    customer_ref text NOT NULL CHECK (customer_ref ~ '^[A-Za-z0-9_-]{1,64}$'),
    nuban text NOT NULL UNIQUE CHECK (nuban ~ '^[0-9]{10}$'),
    name text NOT NULL CHECK (name <> ''),
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'closed')),
    created_at timestamptz NOT NULL,
    closed_at timestamptz,
    PRIMARY KEY (business_id, customer_ref),
    CHECK ((status = 'closed') = (closed_at IS NOT NULL))
);

DROP TRIGGER IF EXISTS virtual_accounts_no_delete ON virtual_accounts;
CREATE TRIGGER virtual_accounts_no_delete BEFORE DELETE ON virtual_accounts FOR EACH ROW EXECUTE FUNCTION ledger_no_delete();

-- +goose Down
DROP TABLE IF EXISTS virtual_accounts;
