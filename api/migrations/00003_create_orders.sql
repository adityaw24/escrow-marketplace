-- +goose Up
CREATE TABLE orders (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    listing_id    UUID NOT NULL REFERENCES listings (id) ON DELETE RESTRICT,
    buyer_id      UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    seller_id     UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    -- Snapshot of the listing at order time: later edits to the listing
    -- must never change what the buyer agreed to pay or receive.
    title         TEXT NOT NULL,
    amount        BIGINT NOT NULL CHECK (amount > 0),
    delivery_days INTEGER NOT NULL CHECK (delivery_days > 0),
    requirements  TEXT NOT NULL DEFAULT '' CHECK (char_length(requirements) <= 2000),
    status        TEXT NOT NULL DEFAULT 'pending_payment' CHECK (status IN
                  ('pending_payment', 'paid', 'in_progress', 'delivered', 'completed', 'cancelled')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    paid_at       TIMESTAMPTZ,
    delivered_at  TIMESTAMPTZ,
    completed_at  TIMESTAMPTZ,
    cancelled_at  TIMESTAMPTZ,
    CHECK (buyer_id <> seller_id)
);

CREATE INDEX orders_buyer_idx ON orders (buyer_id, created_at DESC);
CREATE INDEX orders_seller_idx ON orders (seller_id, created_at DESC);
-- For the job that cancels unpaid orders.
CREATE INDEX orders_pending_idx ON orders (created_at) WHERE status = 'pending_payment';

-- Append-only history of every status change: who did what, and when.
CREATE TABLE order_events (
    id          BIGSERIAL PRIMARY KEY,
    order_id    UUID NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    actor_id    UUID REFERENCES users (id), -- NULL means the system did it
    action      TEXT NOT NULL,
    from_status TEXT,
    to_status   TEXT NOT NULL,
    note        TEXT NOT NULL DEFAULT '' CHECK (char_length(note) <= 2000),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX order_events_order_idx ON order_events (order_id, id);

-- +goose Down
DROP TABLE order_events;
DROP TABLE orders;
