-- +goose Up

-- The platform's cut of an order, fixed when the order is placed so later fee
-- changes never alter what the seller agreed to. Orders from before fees
-- existed keep 0.
ALTER TABLE orders
    ADD COLUMN platform_fee BIGINT NOT NULL DEFAULT 0,
    ADD CONSTRAINT orders_platform_fee_check CHECK (platform_fee >= 0 AND platform_fee < amount);

-- Money sent from a seller's balance to their bank account or e-wallet.
CREATE TABLE payouts (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    seller_id            UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    amount               BIGINT NOT NULL CHECK (amount > 0),
    channel_code         TEXT NOT NULL,
    account_number       TEXT NOT NULL,
    account_holder_name  TEXT NOT NULL,
    provider             TEXT NOT NULL,
    -- The provider's ID for this payout. Set once the provider accepts it.
    provider_ref         TEXT,
    -- pending:    recorded, not yet accepted by the provider
    -- processing: accepted, on its way to the bank
    -- succeeded:  arrived
    -- failed:     did not go out; the money is back in the seller's balance
    -- reversed:   arrived, then the bank sent it back; also back in the balance
    status               TEXT NOT NULL DEFAULT 'pending' CHECK (status IN
                         ('pending', 'processing', 'succeeded', 'failed', 'reversed')),
    failure_code         TEXT,
    estimated_arrival_at TIMESTAMPTZ,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (provider, provider_ref)
);

CREATE INDEX payouts_seller_idx ON payouts (seller_id, created_at DESC);
CREATE INDEX payouts_open_idx ON payouts (created_at) WHERE status IN ('pending', 'processing');

-- Every payout status the provider reported, webhook or status check.
CREATE TABLE payout_events (
    id           BIGSERIAL PRIMARY KEY,
    payout_id    UUID NOT NULL REFERENCES payouts (id) ON DELETE CASCADE,
    status       TEXT NOT NULL,
    source       TEXT NOT NULL CHECK (source IN ('create', 'webhook', 'status_check')),
    payload      JSONB NOT NULL,
    received_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (payout_id, status)
);

-- Double-entry ledger. Every movement of money is one transaction whose
-- entries add up to zero: debits are positive, credits negative.
--
--   platform:cash               asset      money held at the payment provider
--   platform:escrow             liability  buyers' money held until they accept the work
--   platform:fees               revenue    the platform's cut
--   platform:payouts_in_transit liability  sellers' money on its way to their bank
--   seller:<user id>            liability  what the platform owes the seller, available to withdraw
CREATE TABLE ledger_accounts (
    id         BIGSERIAL PRIMARY KEY,
    code       TEXT NOT NULL UNIQUE,
    kind       TEXT NOT NULL CHECK (kind IN ('asset', 'liability', 'revenue')),
    user_id    UUID UNIQUE REFERENCES users (id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE ledger_transactions (
    id         BIGSERIAL PRIMARY KEY,
    kind       TEXT NOT NULL CHECK (kind IN
               ('payment_captured', 'escrow_released',
                'payout_requested', 'payout_succeeded', 'payout_failed', 'payout_reversed')),
    order_id   UUID REFERENCES orders (id) ON DELETE RESTRICT,
    payout_id  UUID REFERENCES payouts (id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK ((order_id IS NULL) <> (payout_id IS NULL))
);

-- Each kind of movement happens at most once per order or payout, so a
-- retried webhook or a double click can never post money twice.
CREATE UNIQUE INDEX ledger_transactions_order_once ON ledger_transactions (kind, order_id) WHERE order_id IS NOT NULL;
CREATE UNIQUE INDEX ledger_transactions_payout_once ON ledger_transactions (kind, payout_id) WHERE payout_id IS NOT NULL;

CREATE TABLE ledger_entries (
    id             BIGSERIAL PRIMARY KEY,
    transaction_id BIGINT NOT NULL REFERENCES ledger_transactions (id) ON DELETE RESTRICT,
    account_id     BIGINT NOT NULL REFERENCES ledger_accounts (id) ON DELETE RESTRICT,
    amount         BIGINT NOT NULL CHECK (amount <> 0)
);

CREATE INDEX ledger_entries_account_idx ON ledger_entries (account_id, id);
CREATE INDEX ledger_entries_transaction_idx ON ledger_entries (transaction_id);

-- A transaction whose entries do not add up to zero cannot be committed.
-- The check is deferred to COMMIT so the entries can be inserted one by one.
-- +goose StatementBegin
CREATE FUNCTION ledger_check_balanced() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF (SELECT COALESCE(SUM(amount), 0) FROM ledger_entries WHERE transaction_id = NEW.transaction_id) <> 0 THEN
        RAISE EXCEPTION 'ledger transaction % does not balance', NEW.transaction_id;
    END IF;
    RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE CONSTRAINT TRIGGER ledger_entries_balanced
    AFTER INSERT ON ledger_entries
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION ledger_check_balanced();

-- The ledger is append-only: mistakes are fixed with a new transaction, never an edit.
-- +goose StatementBegin
CREATE FUNCTION ledger_forbid_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION '% is append-only', TG_TABLE_NAME;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER ledger_entries_append_only BEFORE UPDATE OR DELETE ON ledger_entries
    FOR EACH ROW EXECUTE FUNCTION ledger_forbid_change();
CREATE TRIGGER ledger_transactions_append_only BEFORE UPDATE OR DELETE ON ledger_transactions
    FOR EACH ROW EXECUTE FUNCTION ledger_forbid_change();

-- Backfill: orders paid before the ledger existed get the entries they would have had.
INSERT INTO ledger_accounts (code, kind) VALUES
    ('platform:cash', 'asset'),
    ('platform:escrow', 'liability'),
    ('platform:fees', 'revenue'),
    ('platform:payouts_in_transit', 'liability');

INSERT INTO ledger_accounts (code, kind, user_id)
SELECT DISTINCT 'seller:' || seller_id, 'liability', seller_id
FROM orders WHERE status = 'completed';

WITH captured AS (
    INSERT INTO ledger_transactions (kind, order_id, created_at)
    SELECT 'payment_captured', id, paid_at FROM orders WHERE paid_at IS NOT NULL
    RETURNING id, order_id
)
INSERT INTO ledger_entries (transaction_id, account_id, amount)
SELECT c.id, a.id, CASE a.code WHEN 'platform:cash' THEN o.amount ELSE -o.amount END
FROM captured c
JOIN orders o ON o.id = c.order_id
CROSS JOIN ledger_accounts a
WHERE a.code IN ('platform:cash', 'platform:escrow');

WITH released AS (
    INSERT INTO ledger_transactions (kind, order_id, created_at)
    SELECT 'escrow_released', id, completed_at FROM orders WHERE status = 'completed'
    RETURNING id, order_id
)
INSERT INTO ledger_entries (transaction_id, account_id, amount)
SELECT r.id, a.id, CASE WHEN a.code = 'platform:escrow' THEN o.amount ELSE -o.amount END
FROM released r
JOIN orders o ON o.id = r.order_id
JOIN ledger_accounts a ON a.code = 'platform:escrow' OR a.user_id = o.seller_id;

-- +goose Down
DROP TABLE ledger_entries;
DROP TABLE ledger_transactions;
DROP TABLE ledger_accounts;
DROP FUNCTION ledger_forbid_change();
DROP FUNCTION ledger_check_balanced();
DROP TABLE payout_events;
DROP TABLE payouts;
ALTER TABLE orders DROP COLUMN platform_fee;
