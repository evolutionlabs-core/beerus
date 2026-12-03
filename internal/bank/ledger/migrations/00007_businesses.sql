-- +goose Up
ALTER TABLE gl_accounts DROP CONSTRAINT IF EXISTS gl_accounts_kyc_tier_check;
ALTER TABLE gl_accounts ADD CONSTRAINT gl_accounts_kyc_tier_check CHECK (kyc_tier BETWEEN 0 AND 3);

CREATE TABLE IF NOT EXISTS businesses (
    seq bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    id text NOT NULL UNIQUE,
    idempotency_key text NOT NULL UNIQUE,
    name text NOT NULL CHECK (name <> ''),
    key_sha256 text NOT NULL UNIQUE CHECK (key_sha256 ~ '^[0-9a-f]{64}$'),
    pool_account_id bigint NOT NULL UNIQUE REFERENCES gl_accounts (id),
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'removed')),
    created_at timestamptz NOT NULL,
    removed_at timestamptz,
    CHECK ((status = 'removed') = (removed_at IS NOT NULL))
);

DROP TRIGGER IF EXISTS businesses_no_delete ON businesses;
CREATE TRIGGER businesses_no_delete BEFORE DELETE ON businesses FOR EACH ROW EXECUTE FUNCTION ledger_no_delete();

-- +goose Down
DROP TABLE IF EXISTS businesses;
ALTER TABLE gl_accounts DROP CONSTRAINT IF EXISTS gl_accounts_kyc_tier_check;
ALTER TABLE gl_accounts ADD CONSTRAINT gl_accounts_kyc_tier_check CHECK (kyc_tier BETWEEN 1 AND 3);
