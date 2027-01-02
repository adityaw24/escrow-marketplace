DB_URL ?= postgres://escrow:escrow@localhost:5433/escrow?sslmode=disable
# Inlined into the web build; point it at production with
# make web-build API_URL=https://escrow.wisnuaditya.id
API_URL ?= http://localhost:8080

.PHONY: help dev dev-neon neon-branch seed-demo db-up db-down migrate-up migrate-down migrate-new sqlc api admin vet test test-integration \
	web web-install web-typecheck web-lint web-build web-start check

help:             ## Show available targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-17s\033[0m %s\n", $$1, $$2}'

dev:              ## Run the API (:8080) and the web app (:3001) together; Ctrl+C stops both
	@$(MAKE) --no-print-directory -j2 api web

# Neon branch used by dev-neon: a copy-on-write copy of production, so the demo
# accounts and data are there without touching production.
NEON_BRANCH ?= dev

neon-branch:      ## Create the Neon dev branch from production (NEON_BRANCH=dev)
	neon branches create --name $(NEON_BRANCH) --parent production

dev-neon:         ## Run API + web against the Neon dev branch (creates it if missing)
	@neon branches get $(NEON_BRANCH) >/dev/null 2>&1 || $(MAKE) --no-print-directory neon-branch
	@url=$$(neon connection-string $(NEON_BRANCH) 2>/dev/null | grep -E '^postgres' | head -1); \
	if [ -z "$$url" ]; then echo "no connection string for Neon branch $(NEON_BRANCH): run neon login"; exit 1; fi; \
	DATABASE_URL="$$url" $(MAKE) --no-print-directory dev

seed-demo:        ## Fill DB_URL with demo accounts (password demo-password-123), listings, orders, chat and a payout
	cd api && DATABASE_URL="$(DB_URL)" go run ./cmd/api seed-demo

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

admin:            ## Make a registered user an admin: make admin email=you@example.com
	cd api && DATABASE_URL="$(DB_URL)" go run ./cmd/api promote-admin $(email)

vet:              ## Build and vet the API
	cd api && go build ./... && go vet ./...

TEST_DB_URL ?= postgres://escrow:escrow@localhost:5433/escrow_test?sslmode=disable

test:             ## Run backend unit tests
	cd api && go test ./...

test-integration: ## Run API tests against a real Postgres (wipes the escrow_test database)
	docker compose exec -T postgres psql -U escrow -tAc "SELECT 1 FROM pg_database WHERE datname='escrow_test'" | grep -q 1 \
		|| docker compose exec -T postgres createdb -U escrow escrow_test
	cd api && TEST_DATABASE_URL="$(TEST_DB_URL)" go test -count=1 ./...

web:              ## Run the Next.js frontend on :3001
	cd web && npm run dev

web-install:      ## Install frontend dependencies
	cd web && npm install

web-typecheck:    ## Type-check the frontend
	cd web && npx tsc --noEmit -p .

web-lint:         ## Lint the frontend with ESLint
	cd web && npm run lint

web-build:        ## Production build of the frontend (API_URL=... to target another API)
	cd web && NEXT_PUBLIC_API_URL="$(API_URL)" npm run build

web-start: web-build ## Build, then serve the production frontend on :3001
	cd web && NEXT_PUBLIC_API_URL="$(API_URL)" npm run start

check: vet test web-typecheck web-lint web-build ## Everything CI would run: API vet and tests, web typecheck, lint and build
