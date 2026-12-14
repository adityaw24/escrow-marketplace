-- +goose Up
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TABLE listings (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    seller_id     UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    title         TEXT NOT NULL CHECK (char_length(title) BETWEEN 5 AND 120),
    description   TEXT NOT NULL CHECK (char_length(description) BETWEEN 20 AND 5000),
    category      TEXT NOT NULL CHECK (category IN ('design', 'development', 'writing', 'marketing', 'video', 'other')),
    -- Price in whole rupiah. Money is never stored as a float.
    price         BIGINT NOT NULL CHECK (price BETWEEN 10000 AND 100000000),
    delivery_days INTEGER NOT NULL CHECK (delivery_days BETWEEN 1 AND 90),
    -- Listings are archived, never deleted, because orders will reference them.
    status        TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'paused', 'archived')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX listings_seller_idx ON listings (seller_id, created_at DESC);
CREATE INDEX listings_browse_idx ON listings (status, category, created_at DESC);
-- Speeds up case-insensitive substring search (ILIKE '%term%') on titles.
CREATE INDEX listings_title_trgm_idx ON listings USING gin (title gin_trgm_ops);

-- +goose Down
DROP TABLE listings;
