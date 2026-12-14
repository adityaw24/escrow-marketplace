DB_URL ?= postgres://escrow:escrow@localhost:5433/escrow?sslmode=disable

.PHONY: db-up db-down migrate-up migrate-down migrate-new sqlc api test web

db-up:            ## Start Postgres in Docker
	docker compose up -d --wait postgres

db-down:          ## Stop Postgres
	docker compose down

migrate-up:       ## Apply all migrations
	cd api && go tool goose -dir migrations postgres "$(DB_URL)" up

migrate-down:     ## Roll back the last migration
	cd api && go tool goose -dir migrations postgres "$(DB_URL)" down

migrate-new:      ## Create a migration: make migrate-new name=create_listings
	cd api && go tool goose -dir migrations create $(name) sql

sqlc:             ## Regenerate Go code from queries/*.sql
	cd api && sqlc generate

api:              ## Run the API on :8080
	cd api && go run ./cmd/api

test:             ## Run backend tests
	cd api && go test ./...

web:              ## Run the Next.js frontend on :3001
	cd web && npm run dev
