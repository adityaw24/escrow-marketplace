-- +goose Up
CREATE TABLE payments (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id       UUID NOT NULL REFERENCES orders (id) ON DELETE RESTRICT,
    provider       TEXT NOT NULL,
    -- The provider's ID for this payment (the Xendit invoice ID). Set once the invoice exists.
    provider_ref   TEXT,
    amount         BIGINT NOT NULL CHECK (amount > 0),
    status         TEXT NOT NULL DEFAULT 'pending' CHECK (status IN
                   ('pending', 'paid', 'expired', 'failed', 'refund_required')),
    checkout_url   TEXT,
    payment_method TEXT,
    failure_reason TEXT,
    expires_at     TIMESTAMPTZ,
    paid_at        TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (provider, provider_ref)
);

-- At most one open payment per order, so a double click cannot create two invoices.
CREATE UNIQUE INDEX payments_one_pending_per_order ON payments (order_id) WHERE status = 'pending';
CREATE INDEX payments_order_idx ON payments (order_id, created_at DESC);

-- Every notification received from a provider, webhook or status check.
-- The unique key makes repeated deliveries of the same status a no-op.
CREATE TABLE payment_events (
    id           BIGSERIAL PRIMARY KEY,
    provider     TEXT NOT NULL,
    provider_ref TEXT NOT NULL,
    status       TEXT NOT NULL,
    source       TEXT NOT NULL CHECK (source IN ('webhook', 'status_check')),
    payload      JSONB NOT NULL,
    received_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (provider, provider_ref, status)
);

-- +goose Down
DROP TABLE payment_events;
DROP TABLE payments;
