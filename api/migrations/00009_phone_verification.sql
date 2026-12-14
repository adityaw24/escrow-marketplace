-- +goose Up
-- An optional WhatsApp number, in E.164 form (+6281234567890). An account
-- is verified once its email or its number is confirmed.
ALTER TABLE users
    ADD COLUMN phone TEXT CHECK (phone ~ '^\+[1-9][0-9]{7,14}$'),
    ADD COLUMN phone_verified_at TIMESTAMPTZ;

-- Only a confirmed number is reserved, so nobody can block a number by
-- typing it into an account they never verify.
CREATE UNIQUE INDEX users_verified_phone_key ON users (phone) WHERE phone_verified_at IS NOT NULL;

-- The latest one-time code sent to a user's WhatsApp. Only a hash is kept;
-- attempts caps guessing, after which a new code must be requested.
CREATE TABLE phone_verification_codes (
    user_id    UUID PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    phone      TEXT NOT NULL,
    code_hash  BYTEA NOT NULL,
    attempts   INT NOT NULL DEFAULT 0,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE phone_verification_codes;
DROP INDEX users_verified_phone_key;
ALTER TABLE users DROP COLUMN phone_verified_at, DROP COLUMN phone;
