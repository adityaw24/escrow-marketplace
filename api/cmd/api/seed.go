package main

import (
	"context"
	"errors"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5"

	"escrow-marketplace/api/internal/auth"
)

// demoPassword is published in the README and on the login page.
const demoPassword = "demo-password-123"

var demoUsers = []struct{ email, name, role string }{
	{"demo.buyer@example.com", "Demo Buyer", "buyer"},
	{"demo.seller@example.com", "Demo Seller", "seller"},
	{"demo.admin@example.com", "Demo Admin", "admin"},
}

var demoListings = []struct {
	title, description, category string
	price                        int64
	days                         int32
}{
	{"Desain logo profesional", "Logo modern untuk brand kamu, termasuk 3 revisi dan file vektor.", "design", 150000, 3},
	{"Pembuatan website company profile", "Website company profile responsif dengan Next.js, siap dipasang di domain kamu.", "development", 1000000, 14},
	{"Artikel SEO 1.000 kata", "Artikel blog orisinal yang dioptimasi SEO, termasuk riset kata kunci dan satu revisi.", "writing", 120000, 2},
}

// seedDemo creates the demo accounts (verified, with the published password)
// and a few seller listings. Safe to run again: accounts are updated in place
// and listings are only added when the demo seller has none.
func seedDemo() error {
	if os.Getenv("APP_ENV") == "production" {
		return errors.New("seed-demo refuses to run with APP_ENV=production")
	}
	url, err := databaseURL()
	if err != nil {
		return err
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)

	hash, err := auth.HashPassword(demoPassword)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		ids := map[string]string{}
		for _, u := range demoUsers {
			var id string
			err := tx.QueryRow(ctx, `
				INSERT INTO users (email, name, password_hash, role, email_verified_at)
				VALUES ($1, $2, $3, $4, now())
				ON CONFLICT (email) DO UPDATE
				SET name = EXCLUDED.name, password_hash = EXCLUDED.password_hash, role = EXCLUDED.role,
				    email_verified_at = coalesce(users.email_verified_at, now()), updated_at = now()
				RETURNING id`, u.email, u.name, hash, u.role).Scan(&id)
			if err != nil {
				return err
			}
			ids[u.role] = id
		}

		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM listings WHERE seller_id = $1`, ids["seller"]).Scan(&count); err != nil {
			return err
		}
		if count == 0 {
			for _, l := range demoListings {
				if _, err := tx.Exec(ctx, `
					INSERT INTO listings (seller_id, title, description, category, price, delivery_days)
					VALUES ($1, $2, $3, $4, $5, $6)`,
					ids["seller"], l.title, l.description, l.category, l.price, l.days); err != nil {
					return err
				}
			}
		}
		slog.Info("demo accounts ready", "password", demoPassword, "listings_added", len(demoListings)*boolInt(count == 0))
		return nil
	})
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
