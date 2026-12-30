-- +goose Up
-- When Xendit last delivered each kind of webhook with the right token. The
-- event tables cannot tell: they skip repeated deliveries and payouts we do
-- not know, which is exactly what the dashboard's test button sends.
CREATE TABLE webhook_receipts (
    kind        TEXT PRIMARY KEY CHECK (kind IN ('invoice', 'payout')),
    received_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO webhook_receipts (kind, received_at)
SELECT 'invoice', max(received_at) FROM payment_events WHERE source = 'webhook' HAVING count(*) > 0
UNION ALL
SELECT 'payout', max(received_at) FROM payout_events WHERE source = 'webhook' HAVING count(*) > 0;

-- +goose Down
DROP TABLE webhook_receipts;
