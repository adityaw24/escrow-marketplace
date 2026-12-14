-- name: CreateUser :one
INSERT INTO users (email, name, password_hash, role)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE email = $1;

-- name: GetUserByID :one
SELECT * FROM users WHERE id = $1;

-- name: CreateEmailVerificationToken :exec
INSERT INTO email_verification_tokens (user_id, token_hash, expires_at)
VALUES ($1, $2, $3);

-- name: DeleteEmailVerificationTokens :exec
DELETE FROM email_verification_tokens WHERE user_id = $1;

-- name: LastEmailVerificationSentAt :one
SELECT created_at FROM email_verification_tokens
WHERE user_id = $1
ORDER BY created_at DESC
LIMIT 1;

-- ConsumeEmailVerificationToken deletes an unexpired token, so it works
-- once, and marks its user's email verified.
-- name: ConsumeEmailVerificationToken :one
WITH consumed AS (
    DELETE FROM email_verification_tokens
    WHERE token_hash = $1 AND expires_at > now()
    RETURNING user_id
)
UPDATE users
SET email_verified_at = coalesce(users.email_verified_at, now()), updated_at = now()
FROM consumed
WHERE users.id = consumed.user_id
RETURNING users.*;
