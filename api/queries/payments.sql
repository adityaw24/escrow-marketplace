-- name: CreatePayment :one
INSERT INTO payments (order_id, provider, amount)
VALUES ($1, $2, $3)
RETURNING *;

-- name: AttachPaymentInvoice :one
UPDATE payments
SET provider_ref = $2, checkout_url = $3, expires_at = $4, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: GetPendingPaymentForOrder :one
SELECT * FROM payments WHERE order_id = $1 AND status = 'pending';

-- name: GetLatestPaymentForOrder :one
SELECT * FROM payments WHERE order_id = $1 ORDER BY created_at DESC LIMIT 1;

-- name: LockPayment :one
SELECT * FROM payments WHERE id = $1 FOR UPDATE;

-- name: UpdatePaymentStatus :one
UPDATE payments SET
    status         = sqlc.arg('status'),
    payment_method = COALESCE(sqlc.narg('payment_method'), payment_method),
    failure_reason = COALESCE(sqlc.narg('failure_reason'), failure_reason),
    paid_at        = COALESCE(sqlc.narg('paid_at'), paid_at),
    updated_at     = now()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: InsertPaymentEvent :one
-- Returns no row when this status was already recorded for this payment.
INSERT INTO payment_events (provider, provider_ref, status, source, payload)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (provider, provider_ref, status) DO NOTHING
RETURNING id;

-- name: ListPaymentsToReconcile :many
-- Open payments old enough that a webhook should already have arrived.
SELECT * FROM payments
WHERE status = 'pending' AND provider_ref IS NOT NULL AND created_at < sqlc.arg('created_before')
ORDER BY created_at
LIMIT 50;

-- name: GetUserEmail :one
SELECT email FROM users WHERE id = $1;

-- name: RecordInvoiceWebhookReceipt :exec
INSERT INTO webhook_receipts (kind) VALUES ('invoice')
ON CONFLICT (kind) DO UPDATE SET received_at = now();
