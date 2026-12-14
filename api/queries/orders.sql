-- name: GetListingForOrder :one
SELECT id, seller_id, title, price, delivery_days
FROM listings
WHERE id = $1 AND status = 'active';

-- name: CreateOrder :one
INSERT INTO orders (listing_id, buyer_id, seller_id, title, amount, platform_fee, delivery_days, requirements)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: GetOrder :one
SELECT * FROM orders WHERE id = $1;

-- name: ListOrdersForUser :many
SELECT * FROM orders
WHERE buyer_id = sqlc.arg('user_id') OR seller_id = sqlc.arg('user_id')
ORDER BY created_at DESC
LIMIT 100;

-- name: TransitionOrder :one
-- Compare-and-set on status: if another request changed the order first,
-- no row matches and the caller reports a conflict instead of overwriting it.
UPDATE orders SET
    status       = sqlc.arg('to_status'),
    updated_at   = now(),
    paid_at      = CASE WHEN sqlc.arg('to_status') = 'paid' THEN now() ELSE paid_at END,
    delivered_at = CASE WHEN sqlc.arg('to_status') = 'delivered' THEN now() ELSE delivered_at END,
    completed_at = CASE WHEN sqlc.arg('to_status') = 'completed' THEN now() ELSE completed_at END,
    cancelled_at = CASE WHEN sqlc.arg('to_status') = 'cancelled' THEN now() ELSE cancelled_at END
WHERE id = sqlc.arg('id') AND status = sqlc.arg('from_status')
RETURNING *;

-- name: InsertOrderEvent :exec
INSERT INTO order_events (order_id, actor_id, action, from_status, to_status, note)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ListOrderEvents :many
SELECT e.id, e.actor_id, u.name AS actor_name, e.action, e.from_status, e.to_status, e.note, e.created_at
FROM order_events e
LEFT JOIN users u ON u.id = e.actor_id
WHERE e.order_id = $1
ORDER BY e.id;

-- name: ListUnpaidOrdersBefore :many
SELECT id FROM orders
WHERE status = 'pending_payment' AND created_at < $1
ORDER BY created_at
LIMIT 100;

-- name: ListDeliveredOrdersBefore :many
SELECT id FROM orders
WHERE status = 'delivered' AND delivered_at < $1
ORDER BY delivered_at
LIMIT 100;
