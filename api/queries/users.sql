-- name: CreateUser :one
INSERT INTO users (email, name, password_hash, role, phone)
VALUES ($1, $2, $3, $4, $5)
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

-- name: UpsertPhoneVerificationCode :exec
INSERT INTO phone_verification_codes (user_id, phone, code_hash, expires_at)
VALUES ($1, $2, $3, $4)
ON CONFLICT (user_id) DO UPDATE
SET phone = EXCLUDED.phone, code_hash = EXCLUDED.code_hash, attempts = 0,
    expires_at = EXCLUDED.expires_at, created_at = now();

-- name: LastPhoneCodeSentAt :one
SELECT created_at FROM phone_verification_codes WHERE user_id = $1;

-- ClaimPhoneCodeAttempt counts one guess against the user's live code and
-- returns it for comparing, or no row once it expired or ran out of tries.
-- name: ClaimPhoneCodeAttempt :one
UPDATE phone_verification_codes
SET attempts = attempts + 1
WHERE user_id = $1 AND expires_at > now() AND attempts < sqlc.arg(max_attempts)::int
RETURNING phone, code_hash, attempts;

-- name: DeletePhoneVerificationCode :exec
DELETE FROM phone_verification_codes WHERE user_id = $1;

-- name: MarkPhoneVerified :one
UPDATE users
SET phone_verified_at = now(), updated_at = now()
WHERE id = $1 AND phone = $2
RETURNING *;
