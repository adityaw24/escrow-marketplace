-- name: InsertOrderMessage :one
INSERT INTO order_messages (order_id, sender_id, body)
VALUES ($1, $2, $3)
RETURNING id;

-- name: NotifyOrderMessage :exec
-- Wakes up every API instance streaming this order's chat. Postgres
-- delivers it when the transaction commits, never for a rolled-back message.
SELECT pg_notify('order_messages', sqlc.arg('order_id')::TEXT);

-- name: ListOrderMessagesAfter :many
SELECT m.id, m.order_id, m.sender_id, u.name AS sender_name, m.body, m.created_at
FROM order_messages m
JOIN users u ON u.id = m.sender_id
WHERE m.order_id = sqlc.arg('order_id') AND m.id > sqlc.arg('after_id')
ORDER BY m.id
LIMIT 200;
