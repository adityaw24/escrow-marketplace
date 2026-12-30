-- name: CreatePayout :one
INSERT INTO payouts (seller_id, amount, channel_code, account_number, account_holder_name, provider)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: GetPayout :one
SELECT * FROM payouts WHERE id = $1;

-- name: LockPayout :one
SELECT * FROM payouts WHERE id = $1 FOR UPDATE;

-- name: UpdatePayout :one
UPDATE payouts SET
    status               = sqlc.arg('status'),
    provider_ref         = COALESCE(sqlc.narg('provider_ref'), provider_ref),
    failure_code         = COALESCE(sqlc.narg('failure_code'), failure_code),
    estimated_arrival_at = COALESCE(sqlc.narg('estimated_arrival_at'), estimated_arrival_at),
    updated_at           = now()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: ListPayoutsForSeller :many
SELECT * FROM payouts WHERE seller_id = $1 ORDER BY created_at DESC LIMIT 50;

-- name: ListPayoutsToReconcile :many
-- Open payouts not updated for a while: their webhook may have been lost.
SELECT * FROM payouts
WHERE status IN ('pending', 'processing') AND updated_at < sqlc.arg('updated_before')
ORDER BY created_at
LIMIT 50;

-- name: InsertPayoutEvent :one
-- Returns no row when this status was already recorded for this payout.
INSERT INTO payout_events (payout_id, status, source, payload)
VALUES ($1, $2, $3, $4)
ON CONFLICT (payout_id, status) DO NOTHING
RETURNING id;

-- name: SellerPayoutTotals :one
SELECT
    COALESCE(SUM(amount) FILTER (WHERE status IN ('pending', 'processing')), 0)::BIGINT AS in_transit,
    COALESCE(SUM(amount) FILTER (WHERE status = 'succeeded'), 0)::BIGINT AS paid_out
FROM payouts
WHERE seller_id = $1;

-- name: RecordPayoutWebhookReceipt :exec
INSERT INTO webhook_receipts (kind) VALUES ('payout')
ON CONFLICT (kind) DO UPDATE SET received_at = now();
