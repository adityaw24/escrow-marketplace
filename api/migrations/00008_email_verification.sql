-- +goose Up
ALTER TABLE users ADD COLUMN email_verified_at TIMESTAMPTZ;

-- Accounts created before verification existed keep logging in.
UPDATE users SET email_verified_at = created_at;

-- Links sent to confirm an email address. Only a SHA-256 hash of each token
-- is stored, so a database leak does not hand out working links. A token is
-- deleted when it is used, and a user's old tokens when a new one is sent.
CREATE TABLE email_verification_tokens (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash BYTEA NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX email_verification_tokens_user_id_idx ON email_verification_tokens (user_id);

-- +goose Down
DROP TABLE email_verification_tokens;
ALTER TABLE users DROP COLUMN email_verified_at;
