-- +goose Up
-- Chat between the buyer and the seller of an order.
CREATE TABLE order_messages (
    id         BIGSERIAL PRIMARY KEY,
    order_id   UUID NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    sender_id  UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    body       TEXT NOT NULL CHECK (char_length(body) BETWEEN 1 AND 2000),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX order_messages_order_idx ON order_messages (order_id, id);

-- +goose Down
DROP TABLE order_messages;
