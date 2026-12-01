-- +goose Up
CREATE TABLE IF NOT EXISTS business_transfers (
    business_id text NOT NULL REFERENCES businesses (id),
    reference text NOT NULL CHECK (reference ~ '^[A-Za-z0-9_-]{1,64}$'),
    to_bank text NOT NULL CHECK (to_bank <> ''),
    to_nuban text NOT NULL CHECK (to_nuban ~ '^[0-9]{10}$'),
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    narration text NOT NULL,
    refused_code text CHECK (refused_code <> ''),
    created_at timestamptz NOT NULL,
    PRIMARY KEY (business_id, reference)
);

DROP TRIGGER IF EXISTS business_transfers_no_delete ON business_transfers;
CREATE TRIGGER business_transfers_no_delete BEFORE DELETE ON business_transfers FOR EACH ROW EXECUTE FUNCTION ledger_no_delete();

-- +goose Down
DROP TABLE IF EXISTS business_transfers;
