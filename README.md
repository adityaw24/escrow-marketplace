# Escrow Marketplace

[![CI](https://github.com/adityaw24/escrow-marketplace/actions/workflows/ci.yml/badge.svg)](https://github.com/adityaw24/escrow-marketplace/actions/workflows/ci.yml)

A service marketplace where a buyer's payment is held in escrow and released to the seller only when the work is accepted.

- **Gateway:** Go standard library reverse proxy, the single public entry point
- **Backend:** Go, Gin, PostgreSQL (pgx + sqlc), goose migrations
- **Frontend:** Next.js (App Router), TypeScript, Tailwind CSS

## Architecture

```
                       ┌──────────────────────────────┐
 browser ── :8000 ───▶ │ gateway (Go)                 │
                       │  rate limits · request IDs   │
                       │  body limit · security hdrs  │
                       └───────┬──────────────┬───────┘
                       /api/*  │              │  everything else
                               ▼              ▼
                      ┌──────────────┐  ┌──────────────┐
                      │ API (Go/Gin) │◀─│ web (Next.js)│  Server Components call
                      │    :8080     │  │    :3001     │  the API directly
                      └──────┬───────┘  └──────────────┘
                             ▼
                      ┌──────────────┐
                      │ PostgreSQL   │
                      └──────────────┘
```

The browser only talks to the gateway, so the site and the API share one origin: the session cookie works without CORS, and every API call passes the same rate limits.

## Status

Phase 1 of 4 is in progress.

- [x] Auth: register, login, logout, current user (argon2id password hashing, JWT in an httpOnly cookie)
- [x] Service listings: sellers create, edit, pause and archive services; buyers browse and search
- [x] Orders and the order state machine (payment is simulated in development until the gateway is connected)
- [ ] Payments with Midtrans or Xendit (sandbox), verified webhooks, idempotency
- [ ] Escrow, double-entry ledger, seller withdrawals
- [ ] Realtime chat, background jobs, admin dashboard

## Run locally

Requirements: Go 1.24+, Node 20+, Docker, [sqlc](https://sqlc.dev).

```bash
make db-up                         # Postgres on localhost:5433
cp api/.env.example api/.env       # then set JWT_SECRET (openssl rand -hex 32)
make migrate-up
cd web && npm install && cd ..
```

Then run each of these in its own terminal:

```bash
make api                           # API on :8080
make web                           # Next.js on :3001
make gateway                       # gateway on :8000
```

Open **http://localhost:8000**. Opening :3001 directly shows the pages, but API calls from the browser only work through the gateway.

## API

| Method | Path                    | Auth | Description                     |
| ------ | ----------------------- | ---- | ------------------------------- |
| GET    | `/healthz`              | no   | API and database health         |
| POST   | `/api/v1/auth/register` | no   | Create a buyer or seller        |
| POST   | `/api/v1/auth/login`    | no   | Sets the `access_token` cookie  |
| POST   | `/api/v1/auth/logout`   | no   | Clears the cookie               |
| GET    | `/api/v1/me`            | yes  | Current user                    |
| GET    | `/api/v1/listings`      | no   | Search active listings: `q`, `category`, `page`, `page_size` |
| GET    | `/api/v1/listings/:id`  | no   | One active listing              |
| GET    | `/api/v1/me/listings`   | seller | The seller's own listings (active and paused) |
| POST   | `/api/v1/listings`      | seller | Create a listing              |
| PATCH  | `/api/v1/listings/:id`  | seller (owner) | Update fields or set `status` to `active`/`paused` |
| DELETE | `/api/v1/listings/:id`  | seller (owner) | Archive a listing (kept for order history) |

| POST   | `/api/v1/orders`        | buyer | Order an active listing: `listing_id`, optional `requirements` |
| GET    | `/api/v1/me/orders`     | yes  | Orders where you are the buyer or the seller |
| GET    | `/api/v1/orders/:id`    | buyer or seller of the order | Order, its history, and `available_actions` for you |
| POST   | `/api/v1/orders/:id/actions` | buyer or seller of the order | `{"action": "...", "note": "..."}` |

Errors always have the shape `{"error": {"code": "...", "message": "..."}}`. Validation errors add a message per field:

```json
{"error": {"code": "validation_failed", "message": "some fields are invalid",
           "fields": {"title": "must be at least 5 characters"}}}
```

Another seller's listing returns 404, not 403, so its existence is not revealed.

## Order state machine

```
pending_payment --pay--> paid --start--> in_progress --deliver--> delivered --accept--> completed
      |                                      ^                        |
      +--cancel / expire--> cancelled        +----request_revision----+
```

| Action             | Who    | Note required |
| ------------------ | ------ | ------------- |
| `pay`              | system (payment webhook) | no |
| `cancel`           | buyer  | no |
| `expire`           | system (background job) | no |
| `start`            | seller | no |
| `deliver`          | seller | yes |
| `request_revision` | buyer  | yes |
| `accept`           | buyer  | no |

- All rules live in one table in `api/internal/order/statemachine.go`, and a unit test checks every combination of status, action and party.
- The status update is a compare-and-set (`WHERE status = <expected>`). If two requests race, exactly one wins and the other gets `409 conflict`; an integration test fires 10 concurrent actions to prove it.
- Title, price and delivery time are copied from the listing when the order is placed, so later edits to the listing never change an existing order.
- Every change is written to `order_events` in the same transaction, which gives each order a full history.
- With `APP_ENV=development`, the buyer can trigger `pay` to simulate a payment. It is recorded as a system action, and the route refuses it in any other environment.

## Gateway

| Policy | Default | Why |
| ------ | ------- | --- |
| Rate limit on `/api/*`, per client IP | 20 requests/s, burst 40 | Protects the API from floods |
| Rate limit on login and register, per client IP | 5 per minute | Slows down password guessing |
| Request body limit on `/api/*` | 1 MiB | Rejects oversized uploads before they reach the API, chunked ones included |
| `X-Request-ID` | Kept if well-formed, otherwise generated | The same ID appears in gateway and API logs |
| Security headers | `nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy`, `Permissions-Policy`; HSTS when `HSTS=true` | Safer defaults for every page |
| `X-Forwarded-For` | Client-sent values are dropped | Clients cannot fake their IP to escape rate limits. Set `TRUST_FORWARDED_FOR=true` only behind a load balancer |

Blocked requests get `429` with `Retry-After`, in the same JSON error shape as the API. If an upstream is down, API calls get a JSON `502`. WebSocket upgrades and streamed pages pass through, so Next.js hot reload and streaming work. All settings are environment variables; see `gateway/.env.example`.

## Project layout

```
gateway/
  cmd/gateway/        entry point, graceful shutdown
  internal/gateway/   routing, rate limiter, middleware, tests
api/
  cmd/api/            entry point, graceful shutdown
  internal/config/    environment config
  internal/server/    router and middleware wiring
  internal/auth/      password hashing, JWT, handlers, auth middleware
  internal/listing/   listing service and handlers
  internal/order/     order state machine, service and handlers
  internal/db/        generated by sqlc (do not edit)
  internal/httpx/     JSON error helpers
  migrations/         goose SQL migrations
  queries/            SQL used by sqlc
web/
  src/app/            pages: /, /login, /register, /dashboard, /dashboard/listings,
                      /listings (search), /listings/[id] (server-rendered for SEO),
                      /orders, /orders/[id]
  src/lib/api.ts      typed API client
```

## Development

```bash
make test                          # backend unit tests
make test-integration              # API tests against a real Postgres (uses the escrow_test database)
make test-gateway                  # gateway tests
make migrate-new name=create_listings
make sqlc                          # after changing queries/*.sql
```

## Security notes

- Passwords are hashed with argon2id (OWASP parameters).
- Sessions are JWTs in an `httpOnly`, `SameSite=Lax` cookie, so page scripts cannot read them. Set `COOKIE_SECURE=true` in production (HTTPS).
- Public registration can only create `buyer` or `seller` accounts, never `admin`.
- Failed logins take about the same time whether or not the email exists, so attackers cannot use timing to find registered emails.
