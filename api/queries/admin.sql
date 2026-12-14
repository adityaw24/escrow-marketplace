-- name: CountUsersByRole :many
SELECT role, count(*)::BIGINT AS count FROM users GROUP BY role ORDER BY role;

-- name: CountOrdersByStatus :many
SELECT status, count(*)::BIGINT AS count FROM orders GROUP BY status ORDER BY status;

-- name: GrossMerchandiseValue :one
-- Everything buyers have paid for, completed or not.
SELECT COALESCE(SUM(amount), 0)::BIGINT FROM orders WHERE paid_at IS NOT NULL;

-- name: AdminAttention :one
-- Things a person has to deal with.
SELECT
    (SELECT count(*) FROM payments WHERE status = 'refund_required')::BIGINT AS refunds_required,
    (SELECT count(*) FROM payments WHERE status = 'failed')::BIGINT AS payments_failed,
    (SELECT count(*) FROM payouts WHERE status IN ('failed', 'reversed'))::BIGINT AS payouts_failed,
    (SELECT count(*) FROM payouts WHERE status IN ('pending', 'processing')
        AND created_at < now() - interval '1 day')::BIGINT AS payouts_stuck;

-- name: AdminListOrders :many
SELECT o.id, o.title, o.amount, o.platform_fee, o.status, o.created_at, o.updated_at,
       b.name AS buyer_name, b.email AS buyer_email, s.name AS seller_name, s.email AS seller_email
FROM orders o
JOIN users b ON b.id = o.buyer_id
JOIN users s ON s.id = o.seller_id
WHERE sqlc.narg('status')::TEXT IS NULL OR o.status = sqlc.narg('status')
ORDER BY o.created_at DESC
LIMIT 100;

-- name: AdminListPayments :many
SELECT p.id, p.order_id, o.title AS order_title, p.provider, p.provider_ref, p.amount, p.status,
       p.payment_method, p.failure_reason, p.created_at, p.paid_at
FROM payments p
JOIN orders o ON o.id = p.order_id
WHERE sqlc.narg('status')::TEXT IS NULL OR p.status = sqlc.narg('status')
ORDER BY p.created_at DESC
LIMIT 100;

-- name: AdminListPayouts :many
SELECT p.id, p.seller_id, u.name AS seller_name, u.email AS seller_email, p.amount, p.channel_code,
       p.account_number, p.account_holder_name, p.provider_ref, p.status, p.failure_code, p.created_at, p.updated_at
FROM payouts p
JOIN users u ON u.id = p.seller_id
WHERE sqlc.narg('status')::TEXT IS NULL OR p.status = sqlc.narg('status')
ORDER BY p.created_at DESC
LIMIT 100;

-- name: PromoteToAdmin :one
UPDATE users SET role = 'admin', updated_at = now() WHERE email = lower(sqlc.arg('email')) RETURNING id;
