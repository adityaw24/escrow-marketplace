# Escrow Marketplace

[![CI](https://github.com/adityaw24/escrow-marketplace/actions/workflows/ci.yml/badge.svg)](https://github.com/adityaw24/escrow-marketplace/actions/workflows/ci.yml)

A service marketplace where a buyer's payment is held in escrow and released to the seller only when the work is accepted.

- **Backend:** Go, Gin, PostgreSQL (pgx + sqlc), goose migrations
- **Frontend:** Next.js (App Router), TypeScript, Tailwind CSS

## Architecture

```
                 pages                         API calls (fetch, credentials: include)
 browser ───────────────▶ web: yourdomain.com      browser ──────────▶ api.yourdomain.com
                          Next.js on Vercel                            Go API on Fly.io ──▶ PostgreSQL
                               │                                               ▲
                               └──── Server Components fetch public data ──────┘
```

- The web app and the API run on separate subdomains of one domain, so each can be deployed and scaled on its own.
- The browser calls the API directly. The API sees the real client IP, which its per-IP rate limits need.
- The API sets the `httpOnly` session cookie on its own host. `yourdomain.com` and `api.yourdomain.com` are the same *site*, so `SameSite=Lax` cookies are sent on these calls.
- CORS allows only the web app's origin. Requests from any other origin are refused with 403 before reaching a handler, which also blocks cross-site form posts (CSRF).

## Status

Phase 1 of 4 is in progress.

- [x] Auth: register, login, logout, current user (argon2id password hashing, JWT in an httpOnly cookie)
- [x] Service listings: sellers create, edit, pause and archive services; buyers browse and search
- [x] Orders and the order state machine
- [x] Payments with Xendit: hosted invoice page, verified and idempotent webhooks, status checks for missed webhooks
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
```

Open **http://localhost:3001**. The browser calls the API on http://localhost:8080 (`NEXT_PUBLIC_API_URL`).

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
| POST   | `/api/v1/orders/:id/payment` | buyer of the order | Returns the Xendit payment page (`checkout_url`), reusing an open one |
| GET    | `/api/v1/orders/:id/payment` | buyer or seller of the order | Latest payment, or `null` |
| POST   | `/api/webhooks/xendit/invoice` | `x-callback-token` | Xendit invoice webhook |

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
- Without a Xendit key and with `APP_ENV=development`, the buyer can trigger `pay` to simulate a payment. It is recorded as a system action. With Xendit configured, or in any other environment, it is refused.

## Request protection

Middleware in `api/internal/middleware` runs on every API request.

| Policy | Default | Why |
| ------ | ------- | --- |
| Rate limit on `/api/v1/*`, per client IP | 20 requests/s, burst 40 | Protects the API from floods |
| Rate limit on login and register, per client IP | 5 per minute | Slows down password guessing |
| Request body limit | 1 MiB | Rejects oversized bodies, chunked ones included |
| `X-Request-ID` | Kept if well-formed, otherwise generated | Returned to the client and written to every log line |
| Security headers | `nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy`; HSTS when `HSTS=true` | Safer defaults |

Blocked requests get `429` with `Retry-After`. All limits are environment variables (see `api/.env.example`); a rate of `0` turns a limit off.

**Client IP.** By default the client IP is the TCP peer, and `X-Forwarded-For` is ignored, so clients cannot fake their IP to escape the limits. When the API is only reachable through a hosting platform, set `CLIENT_IP_HEADER` to the header that platform sets (Fly.io: `Fly-Client-IP`, Cloudflare: `CF-Connecting-IP`).

## Deploying

Both apps need a custom domain. If the web app stays on `*.vercel.app`, the API cookie becomes a third-party cookie, which browsers increasingly block, and login breaks.

**API** (for example `api.yourdomain.com` on Fly.io)

| Variable | Value |
| -------- | ----- |
| `APP_ENV` | `production` (also disables simulated payments) |
| `CORS_ORIGINS` | `https://yourdomain.com` |
| `COOKIE_SECURE` | `true` |
| `HSTS` | `true` |
| `CLIENT_IP_HEADER` | `Fly-Client-IP` on Fly.io |
| `WEB_URL` | `https://yourdomain.com` (where Xendit sends the buyer back) |
| `DATABASE_URL`, `JWT_SECRET`, `XENDIT_SECRET_KEY`, `XENDIT_CALLBACK_TOKEN` | secrets. Production refuses to start without a Xendit key |

**Web** (for example `yourdomain.com` on Vercel)

| Variable | Value |
| -------- | ----- |
| `NEXT_PUBLIC_API_URL` | `https://api.yourdomain.com`. It is inlined at build time, so rebuild after changing it |
| `API_URL` | optional private address for Server Components |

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
- Without a Xendit key and with `APP_ENV=development`, the buyer can trigger `pay` to simulate a payment. It is recorded as a system action. With Xendit configured, or in any other environment, it is refused.

## Request protection

Middleware in `api/internal/middleware` runs on every API request.

| Policy | Default | Why |
| ------ | ------- | --- |
| Rate limit on `/api/v1/*`, per client IP | 20 requests/s, burst 40 | Protects the API from floods |
| Rate limit on login and register, per client IP | 5 per minute | Slows down password guessing |
| Request body limit | 1 MiB | Rejects oversized bodies, chunked ones included |
| `X-Request-ID` | Kept if well-formed, otherwise generated | Returned to the client and written to every log line |
| Security headers | `nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy`; HSTS when `HSTS=true` | Safer defaults |

Blocked requests get `429` with `Retry-After`. All limits are environment variables (see `api/.env.example`); a rate of `0` turns a limit off.

**Client IP.** The API reads `X-Forwarded-For` only from `TRUSTED_PROXIES` (the Next.js server, loopback by default), so clients cannot fake their IP to escape the limits. In production, the API must see the real client IP, or every user would share one rate-limit bucket. Either run Next.js and the API in the same private network and list Next.js's address in `TRUSTED_PROXIES`, or have the browser call the API on its own subdomain.

## Payments (Xendit)

```
buyer clicks Pay ──▶ API creates a Xendit invoice (amount from the order) ──▶ buyer pays on Xendit's page
                                                                                        │
order: pending_payment ──pay──▶ paid  ◀── webhook (x-callback-token) or status check ◀──┘
```

- **One invoice per order at a time.** A partial unique index allows only one open payment per order, so double clicks reuse the same page. A new invoice is only created after the previous one expired or failed.
- **The amount comes from the order** in the database, never from the browser, and the paid amount in the notification must match it exactly. Otherwise the order is not marked as paid.
- **Webhooks are verified** with the `x-callback-token` header, compared in constant time. Xendit does not sign invoice webhooks, so this token must stay secret.
- **Idempotent.** Every notification is stored in `payment_events` with a unique key on (invoice, status). A repeated webhook, or a status check after the webhook, does nothing the second time. The payment row is locked while a notification is applied, so concurrent deliveries cannot both pay.
- **One transaction.** Marking the payment as paid, moving the order to `paid`, and writing the order history commit together or not at all. If processing fails, the API answers 500 and Xendit retries.
- **Missed webhooks.** Every `PAYMENT_RECONCILE_EVERY` (1 minute), the API asks Xendit about open payments. This also makes local development work without a public webhook URL.
- **Edge cases.**

  | Situation | Result |
  | --------- | ------ |
  | Paid amount differs from the order | Payment `failed`, order unchanged, logged as a warning |
  | Payment arrives after the buyer cancelled | Payment `refund_required`, order stays `cancelled` |
  | Invoice expires | Payment `expired`; the buyer can open a new payment page |
  | Webhook for an invoice we do not know | Ignored with 200, so Xendit stops retrying |

### Set up Xendit (test mode)

1. Create an account at dashboard.xendit.co and switch to **Test mode**.
2. **Settings → API keys:** create a secret key with write access to Money-in (invoices). Put it in `api/.env` as `XENDIT_SECRET_KEY`.
3. **Settings → Webhooks:** copy the verification token into `XENDIT_CALLBACK_TOKEN`, and set the **Invoices paid** URL to `https://<your API>/api/webhooks/xendit/invoice`.
4. Restart the API. The order page now shows **Pay with Xendit**, and Xendit's test payment page can simulate a payment.

Locally, Xendit cannot reach `localhost`, so the status check picks up payments within about a minute. To receive webhooks locally, expose the API with a tunnel (for example `cloudflared tunnel --url http://localhost:8080`) and use that URL in the dashboard.

## Project layout

```
api/
  cmd/api/            entry point, graceful shutdown
  internal/config/    environment config
  internal/server/    router and middleware wiring
  internal/auth/      password hashing, JWT, handlers, auth middleware
  internal/listing/   listing service and handlers
  internal/order/     order state machine, service and handlers
  internal/payment/   Xendit client, checkout, webhook handling, status checks
  internal/db/        generated by sqlc (do not edit)
  internal/middleware/ rate limits, body limit, request IDs, security headers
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
make migrate-new name=create_listings
make sqlc                          # after changing queries/*.sql
```

## Security notes

- Passwords are hashed with argon2id (OWASP parameters).
- Sessions are JWTs in an `httpOnly`, `SameSite=Lax` cookie, so page scripts cannot read them. Set `COOKIE_SECURE=true` in production (HTTPS).
- Public registration can only create `buyer` or `seller` accounts, never `admin`.
- Failed logins take about the same time whether or not the email exists, so attackers cannot use timing to find registered emails.
