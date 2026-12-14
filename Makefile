DB_URL ?= postgres://escrow:escrow@localhost:5433/escrow?sslmode=disable

.PHONY: db-up db-down migrate-up migrate-down migrate-new sqlc api gateway test test-integration test-gateway web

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

TEST_DB_URL ?= postgres://escrow:escrow@localhost:5433/escrow_test?sslmode=disable

gateway:          ## Run the API gateway on :8000 (open http://localhost:8000)
	cd gateway && go run ./cmd/gateway

test-gateway:     ## Run gateway tests
	cd gateway && go test -race ./...

test:             ## Run backend unit tests
	cd api && go test ./...

test-integration: ## Run API tests against a real Postgres (wipes the escrow_test database)
	docker compose exec -T postgres psql -U escrow -tAc "SELECT 1 FROM pg_database WHERE datname='escrow_test'" | grep -q 1 \
		|| docker compose exec -T postgres createdb -U escrow escrow_test
	cd api && TEST_DATABASE_URL="$(TEST_DB_URL)" go test -count=1 ./...

web:              ## Run the Next.js frontend on :3001
	cd web && npm run dev
