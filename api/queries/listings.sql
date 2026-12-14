-- name: CreateListing :one
INSERT INTO listings (seller_id, title, description, category, price, delivery_days)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: GetActiveListing :one
SELECT l.id, l.seller_id, u.name AS seller_name, l.title, l.description, l.category,
       l.price, l.delivery_days, l.status, l.created_at, l.updated_at
FROM listings l
JOIN users u ON u.id = l.seller_id
WHERE l.id = $1 AND l.status = 'active';

-- name: SearchActiveListings :many
SELECT l.id, l.seller_id, u.name AS seller_name, l.title, l.description, l.category,
       l.price, l.delivery_days, l.status, l.created_at, l.updated_at
FROM listings l
JOIN users u ON u.id = l.seller_id
WHERE l.status = 'active'
  AND (sqlc.narg('category')::text IS NULL OR l.category = sqlc.narg('category'))
  AND (sqlc.narg('query')::text IS NULL OR l.title ILIKE '%' || sqlc.narg('query') || '%')
ORDER BY l.created_at DESC, l.id
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountActiveListings :one
SELECT count(*)
FROM listings l
WHERE l.status = 'active'
  AND (sqlc.narg('category')::text IS NULL OR l.category = sqlc.narg('category'))
  AND (sqlc.narg('query')::text IS NULL OR l.title ILIKE '%' || sqlc.narg('query') || '%');

-- name: ListListingsBySeller :many
SELECT * FROM listings
WHERE seller_id = $1 AND status <> 'archived'
ORDER BY created_at DESC;

-- name: UpdateListing :one
-- Only the owner can update, and archived listings are frozen.
UPDATE listings SET
    title         = COALESCE(sqlc.narg('title'), title),
    description   = COALESCE(sqlc.narg('description'), description),
    category      = COALESCE(sqlc.narg('category'), category),
    price         = COALESCE(sqlc.narg('price'), price),
    delivery_days = COALESCE(sqlc.narg('delivery_days'), delivery_days),
    status        = COALESCE(sqlc.narg('status'), status),
    updated_at    = now()
WHERE id = sqlc.arg('id') AND seller_id = sqlc.arg('seller_id') AND status <> 'archived'
RETURNING *;

-- name: ArchiveListing :execrows
UPDATE listings SET status = 'archived', updated_at = now()
WHERE id = $1 AND seller_id = $2 AND status <> 'archived';
