# Escrow Marketplace

[![CI](https://github.com/adityaw24/escrow-marketplace/actions/workflows/ci.yml/badge.svg)](https://github.com/adityaw24/escrow-marketplace/actions/workflows/ci.yml)

A service marketplace where a buyer's payment is held in escrow and released to the seller only when the work is accepted.

- **Backend:** Go, Gin, PostgreSQL (pgx + sqlc), goose migrations, WebSockets, Xendit (payments and payouts)
- **Frontend:** Next.js (App Router), TypeScript, Tailwind CSS

## Live demo

**https://escrow.wisnuaditya.id**

| Role | Email | Password | Try |
|---|---|---|---|
| Buyer | `demo.buyer@example.com` | `demo-password-123` | Order a service, pay, chat with the seller, accept the delivery |
| Seller | `demo.seller@example.com` | `demo-password-123` | Manage listings, start and deliver orders, see the wallet and request a payout |
| Admin | `demo.admin@example.com` | `demo-password-123` | Overview of escrow balances, orders, payments, payouts and the ledger |

- Use **Chrome or Edge**. The web app and the API are on different domains, so the session cookie is a partitioned third-party cookie, which Safari and Firefox (strict mode) block. See [Deploying](#deploying).
- Xendit runs in **test mode**: no real money moves. On the Xendit payment page, pick a method and use its test or simulate option to complete the payment.
- To see the whole flow, open the buyer and the seller in two browser profiles: chat is live, and the order updates for both.
- These are shared demo accounts with demo data. Do not enter real personal or payment details.

`make seed-demo` fills a database (`DB_URL`, the local Docker one by default) with this demo data: the three accounts above, five more sellers and three more buyers (same password), 19 listings across every category, and 20 orders in every status with their history, chat messages, payments, ledger entries and one settled payout. Open orders stay inside the payment and auto-accept windows, so the background jobs leave them alone right after seeding. It is safe to run again: orders are only added the first time, and orders already in the database are left alone. It refuses to run with `APP_ENV=production`.

## Architecture

```
                 pages                         API calls (fetch, credentials: include)
 browser ───────────────▶ web: yourdomain.com      browser ──────────▶ api.yourdomain.com
                          Next.js on Vercel                            Go API on Railway ──▶ PostgreSQL
                               │                                               ▲
                               └──── Server Components fetch public data ──────┘
```

- The web app and the API run on separate subdomains of one domain, so each can be deployed and scaled on its own.
- The browser calls the API directly. The API sees the real client IP, which its per-IP rate limits need.
- The API sets the `httpOnly` session cookie on its own host. `yourdomain.com` and `api.yourdomain.com` are the same *site*, so `SameSite=Lax` cookies are sent on these calls.
- CORS allows only the web app's origin. Requests from any other origin are refused with 403 before reaching a handler, which also blocks cross-site form posts (CSRF).

## Status

- [x] Auth: register, login, logout, current user (argon2id password hashing, JWT in an httpOnly cookie)
- [x] Account verification: new accounts confirm their email (one-time link over Gmail SMTP) or their optional WhatsApp number (six-digit code over the WhatsApp Cloud API) before they can log in
- [x] Service listings: sellers create, edit, pause and archive services; buyers browse and search
- [x] Orders and the order state machine
- [x] Payments with Xendit: hosted invoice page, verified and idempotent webhooks, status checks for missed webhooks
- [x] Escrow with a double-entry ledger, platform fee, seller withdrawals through Xendit Payouts
- [x] Background job for order deadlines: cancel unpaid orders, accept deliveries the buyer ignores
- [x] Realtime chat per order over WebSocket, across API instances with Postgres LISTEN/NOTIFY
- [x] Admin dashboard: totals, the books, orders (with history and chat for disputes), payments and payouts that need a person
- [x] Production image and deploy setup (Railway for the API, Vercel for the web app)
- [x] Live: web on Vercel (https://escrow.wisnuaditya.id), API on Railway, Postgres on Neon, Xendit in test mode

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

New accounts must confirm their email or WhatsApp number before logging in. Locally, without `SMTP_HOST` or `WHATSAPP_ACCESS_TOKEN`, the API writes the message to its log instead of sending it: open the `/verify-email?token=…` link from the `email not sent` line, or type the code from the `whatsapp code not sent` line. To send for real, see [Account verification](#account-verification).

## API

| Method | Path                    | Auth | Description                     |
| ------ | ----------------------- | ---- | ------------------------------- |
| GET    | `/healthz`              | no   | API and database health         |
| POST   | `/api/v1/auth/register` | no   | Create a buyer or seller        |
| POST   | `/api/v1/auth/login`    | no   | Sets the `access_token` cookie; `403 account_not_verified` (with the ways to verify) until the email or number is confirmed |
| POST   | `/api/v1/auth/verify-email` | no | Confirms the email with the link's `token`, then logs in like `login` |
| POST   | `/api/v1/auth/resend-verification` | no | Emails a new link; always `202`, so it reveals nothing about accounts |
| GET    | `/api/v1/auth/verification-methods` | no | Whether WhatsApp verification is available |
| POST   | `/api/v1/auth/whatsapp/send-code` | no | Sends a new WhatsApp code to an unverified account's number; always `202` |
| POST   | `/api/v1/auth/whatsapp/verify` | no | Checks the six-digit code, then logs in like `login` |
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
| POST   | `/api/v1/orders/:id/payment/refresh` | buyer or seller of the order | Latest payment, first checked with Xendit if still open (at most every 3 s per payment) |
| POST   | `/api/webhooks/xendit/invoice` | `x-callback-token` | Xendit invoice webhook |
| GET    | `/api/v1/orders/:id/messages` | buyer or seller of the order | Chat messages, oldest first; `after=<id>` for newer ones |
| POST   | `/api/v1/orders/:id/messages` | buyer or seller of the order | Send `{"body": "..."}` (at most 30 a minute) |
| GET    | `/api/v1/orders/:id/messages/ws` | buyer or seller of the order | WebSocket: the messages after `after=<id>`, then each new one live |
| GET    | `/api/v1/wallet`        | seller | Balances (available, in escrow, on its way, paid out), payout channels, recent payouts |
| GET    | `/api/v1/wallet/entries` | seller | The seller's ledger history, newest first |
| POST   | `/api/v1/payouts`       | seller | Withdraw: `amount`, `channel_code`, `account_number`, `account_holder_name` |
| POST   | `/api/webhooks/xendit/payout` | `x-callback-token` | Xendit payout webhook |
| GET    | `/api/v1/admin/overview` | admin | GMV, ledger balances, counts, and what needs attention |
| GET    | `/api/v1/admin/orders`  | admin | Latest orders, `status=` to filter |
| GET    | `/api/v1/admin/orders/:id` | admin | One order with its history and chat |
| GET    | `/api/v1/admin/payments`, `/api/v1/admin/payouts` | admin | Latest payments and payouts, `status=` to filter |
| GET    | `/api/v1/admin/webhooks` | admin | When each Xendit webhook last arrived, and the latest invoice and payout notifications, `source=webhook\|status_check\|create` to filter |
| GET    | `/api/v1/admin/ledger`  | admin | Every ledger account's balance, and whether debits equal credits |

Errors always have the shape `{"error": {"code": "...", "message": "..."}}`. Validation errors add a message per field:

```json
{"error": {"code": "validation_failed", "message": "some fields are invalid",
           "fields": {"title": "must be at least 5 characters"}}}
```

Another seller's listing returns 404, not 403, so its existence is not revealed.

## Order state machine

```
pending_payment --pay--> paid --start--> in_progress --deliver--> delivered --accept / auto_accept--> completed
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
| `auto_accept`      | system (background job) | no |

- All rules live in one table in `api/internal/order/statemachine.go`, and a unit test checks every combination of status, action and party.
- The status update is a compare-and-set (`WHERE status = <expected>`). If two requests race, exactly one wins and the other gets `409 conflict`; an integration test fires 10 concurrent actions to prove it.
- Title, price and delivery time are copied from the listing when the order is placed, so later edits to the listing never change an existing order.
- Every change is written to `order_events` in the same transaction, which gives each order a full history.
- **Deadlines.** A background job runs every `JOBS_EVERY` (1 minute). It cancels orders still unpaid after `ORDER_PAYMENT_WINDOW` (25 hours, longer than the 24-hour invoice so a payment page never outlives its order). It also accepts deliveries the buyer has not answered within `AUTO_ACCEPT_AFTER` (3 days), which releases the escrow, so a silent buyer cannot hold the seller's money forever. Both deadlines are shown on the order page. A Postgres advisory lock lets only one API instance run the job at a time, and an order the buyer acts on at the last moment loses nothing: the compare-and-set makes the job skip it.
- Without a Xendit key and with `APP_ENV=development`, the buyer can trigger `pay` to simulate a payment. It is recorded as a system action. With Xendit configured, or in any other environment, it is refused.

## Request protection

Middleware in `api/internal/middleware` runs on every API request.

| Policy | Default | Why |
| ------ | ------- | --- |
| Rate limit on `/api/v1/*`, per client IP | 20 requests/s, burst 40 | Protects the API from floods |
| Rate limit on login and register, per client IP | 5 per minute | Slows down password guessing |
| Rate limit on resending links and codes and checking codes, per client IP | 10 per minute | Caps the messages a client can trigger and code guessing |
| Request body limit | 1 MiB | Rejects oversized bodies, chunked ones included |
| `X-Request-ID` | Kept if well-formed, otherwise generated | Returned to the client and written to every log line |
| Security headers | `nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy`; HSTS when `HSTS=true` | Safer defaults |

Blocked requests get `429` with `Retry-After`. All limits are environment variables (see `api/.env.example`); a rate of `0` turns a limit off.

**Client IP.** By default the client IP is the TCP peer, and `X-Forwarded-For` is ignored, so clients cannot fake their IP to escape the limits. When the API is only reachable through a hosting platform, set `CLIENT_IP_HEADER` to the header that platform sets (Railway: `X-Real-IP`, Fly.io: `Fly-Client-IP`, Cloudflare: `CF-Connecting-IP`).

## Deploying

The API runs on Railway as one Docker image; the web app runs on Vercel. Browsers only use the web app's domain: `web/vercel.json` passes `/api` on to Railway, so the session cookie is first-party and the API needs no domain of its own.

**Chat sockets** are the exception. Vercel does not pass WebSockets on, so they connect to the API's `railway.app` address, where the cookie is not sent. The page first gets a ticket for that order's chat, valid for 30 seconds.

**The API's own address is closed** with `PROXY_REQUIRED=true`: without Vercel's secret it only serves `/healthz` and chat sockets. Otherwise anyone could skip Vercel and make up the client IP the rate limits rely on.

**Switching** from a separate API domain without downtime: add the `railway.app` domain and `PROXY_SECRET` on Railway, set the Vercel variables and deploy, change the Xendit webhooks, and check that a webhook arrives. Only then set `PROXY_REQUIRED=true` and remove the old API domain. Everyone has to log in once more.

**Without a domain** (`*.vercel.app` calling `*.up.railway.app`), the two are different sites and a `SameSite=Lax` cookie is never sent, so login fails. Set `COOKIE_CROSS_SITE=true` (with `COOKIE_SECURE=true`) to send it as `SameSite=None; Partitioned`. Partitioned (CHIPS) means the browser keeps it only for the web app's site. This works in Chrome and Edge. Browsers that block third-party cookies (Safari, Firefox in strict mode) still refuse it, so treat it as a demo setup. CSRF protection still holds: the API refuses requests whose `Origin` is not in `CORS_ORIGINS`, and JSON requests always need a preflight.

**The image.** `api/Dockerfile` builds a static binary into a distroless, non-root image of about 40 MB. The migrations are embedded in the binary:

| Command | Does |
| ------- | ---- |
| `/app/api` | Serves the API (also runs the payment and payout status checks, the order deadline job and the chat hub) |
| `/app/api migrate` | Applies pending migrations; Railway runs it before each deploy as the pre-deploy command |
| `/app/api promote-admin <email>` | Makes a registered user an admin |

CI builds the image on every pull request.

### 1. Database

Any Postgres 15+ works (Neon, Supabase, Railway Postgres). The connection must support `LISTEN` for the chat: use a direct or session-mode URL, not a transaction-mode pooler.

### 2. API on Railway

In Railway, create a service from the GitHub repository and set it up in the service's **Settings**:

| Setting | Value |
| ------- | ----- |
| Root Directory | `/api` (Railway builds `api/Dockerfile`) |
| Watch Paths | `/api/**`, so changes to the web app do not redeploy the API |
| Pre-deploy Command | `/app/api migrate`. A Railway command replaces the image's entrypoint, so it names the binary |
| Healthcheck Path | `/healthz` |
| Replicas | 1. The background jobs take a Postgres lock, so more replicas are safe but not needed |
| Networking | A generated `railway.app` domain with target port `8080` |

Then add the variables below under **Variables**. Railway keeps the service running, which the API needs because the background work lives in it. Production refuses to start without a Xendit key, a callback token, SMTP settings, or a 32-character JWT secret.

To make an admin after registering, run `/app/api promote-admin you@yourdomain.com` with `railway ssh` or as a one-off pre-deploy command.

| Variable | Value |
| -------- | ----- |
| `APP_ENV`, `HTTP_ADDR` | `production`, `:8080` |
| `COOKIE_SECURE`, `HSTS` | `true`, `true` |
| `CLIENT_IP_HEADER` | `X-Real-IP`: the client address Railway's proxy sets, used by the rate limits |
| `PROXY_SECRET`, `PROXY_REQUIRED` | secret from `openssl rand -hex 32`, the same as on Vercel; `true` |
| `CORS_ORIGINS` | `https://yourdomain.com`: the only origin allowed to call the API with cookies or open chat sockets |
| `WEB_URL` | `https://yourdomain.com`: where Xendit sends the buyer back |
| `DATABASE_URL`, `JWT_SECRET`, `XENDIT_SECRET_KEY`, `XENDIT_CALLBACK_TOKEN` | secrets |
| `XENDIT_PAYOUT_SECRET_KEY` | secret: a separate key with the money-out permission. Without it, withdrawals are unavailable |
| `SMTP_HOST`, `SMTP_PORT` | `smtp.gmail.com`, `587` |
| `SMTP_USERNAME`, `SMTP_PASSWORD`, `MAIL_FROM` | secrets: the Gmail address, its app password, and the sender shown to users |
| `WHATSAPP_ACCESS_TOKEN`, `WHATSAPP_PHONE_NUMBER_ID` | optional secrets: turn on WhatsApp verification (plus `WHATSAPP_TEMPLATE`, `WHATSAPP_TEMPLATE_LANG`) |
| `PLATFORM_FEE_BPS`, `MIN_PAYOUT` | platform fee in basis points (default `500` = 5%), smallest withdrawal (default `10000`) |
| `ORDER_PAYMENT_WINDOW`, `AUTO_ACCEPT_AFTER` | order deadlines (default `25h` and `72h`) |

### 3. Web on Vercel

Import the repository, set **Root Directory** to `web`, and add:

| Variable | Value |
| -------- | ----- |
| `API_ORIGIN` | the API's `https://….up.railway.app` address, without a slash at the end |
| `PROXY_SECRET` | the same value as on Railway |
| `NEXT_PUBLIC_API_URL` | `https://yourdomain.com`. It is inlined at build time, so redeploy after changing it |
| `NEXT_PUBLIC_WS_ORIGIN` | the same address as `API_ORIGIN`, for chat sockets |

Then add `yourdomain.com` under **Domains**.

### 4. Xendit webhooks

In the Xendit dashboard (live mode), set **Invoices paid** to `https://yourdomain.com/api/webhooks/xendit/invoice` and **Payouts** to `https://yourdomain.com/api/webhooks/xendit/payout`. Use live keys only in Railway variables, never in files or chat.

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
- **Returning from Xendit.** The invoice redirects the buyer to `/orders/:id/payment/return`, not to the order. That page calls `POST /orders/:id/payment/refresh`, which checks the invoice with Xendit right away, so the result shows in seconds even when the webhook is late or lost. The redirect itself is never trusted: only Xendit's answer changes the payment, through the same idempotent path as the webhook. Checks are limited to one per payment every 3 seconds, so a polling page cannot flood Xendit.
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

Locally, Xendit cannot reach `localhost`. The return page confirms a payment as soon as you come back from Xendit, and the status check picks up the rest within about a minute. To receive webhooks locally, expose the API with a tunnel (for example `cloudflared tunnel --url http://localhost:8080`) and use that URL in the dashboard.

## Account verification

Registration asks for an optional WhatsApp number. With a number, and WhatsApp configured, the user chooses to verify **by email** (a link) or **by WhatsApp** (a six-digit code); without one, email it is. Until either is confirmed, login answers `403 account_not_verified` (only after a correct password, so strangers learn nothing) with the email and the masked number, and the web app offers to resend the link or send a code.

### By email

- The token is 32 random bytes. Only its SHA-256 hash is stored (`email_verification_tokens`), so a database leak does not expose working links.
- A link works once and expires after `EMAIL_VERIFICATION_TTL` (default `24h`). Sending a new link replaces the old ones.
- Opening the link shows a **Confirm my email** button rather than confirming on load, so mail scanners that open links cannot use up the token. Confirming logs the user in.
- `resend-verification` always answers `202`. It sends nothing for unknown or already verified addresses, or within a minute of the last link.
- Accounts that existed before this feature were marked verified by the migration.

### By WhatsApp

- Numbers are stored in E.164 form. Indonesian forms are accepted: `0812…`, `812…`, `62812…` and `+62 812-…` all become `+62812…`.
- The code is six random digits, valid for `WHATSAPP_CODE_TTL` (default `10m`), stored only as a hash. One code allows five tries; after that, or once it expires, a new code is needed (at most one a minute).
- Only a **verified** number is unique, so typing someone else's number into an account that never verifies blocks nobody.
- Codes go out through Meta's WhatsApp Cloud API as an approved **authentication template** (Meta only lets businesses start a chat with a template).

### Set up WhatsApp (Meta Cloud API)

1. At https://developers.facebook.com create an app of type **Business** and add the **WhatsApp** product. Meta gives you a test number, which can send to up to five numbers you add as recipients.
2. In **WhatsApp Manager → Message templates**, create a template in the **Authentication** category with a **Copy code** button (for example named `verification_code`, language English). Wait for it to be approved.
3. Create a **system user** in Business Settings, give it the app with `whatsapp_business_messaging`, and generate a permanent token. The temporary token on the API Setup page expires in 24 hours.
4. Set `WHATSAPP_ACCESS_TOKEN` (secret), `WHATSAPP_PHONE_NUMBER_ID` (from API Setup, not the number itself), `WHATSAPP_TEMPLATE` and `WHATSAPP_TEMPLATE_LANG` (for example `en_US`).

WhatsApp is optional: without `WHATSAPP_ACCESS_TOKEN`, production offers email only.

### Set up Gmail SMTP

1. Use a dedicated Gmail account for the app if you can. Turn on **2-Step Verification** (Google Account → Security).
2. Create an **app password**: Google Account → Security → App passwords (or https://myaccount.google.com/apppasswords). Copy the 16 characters.
3. Locally, put them in `api/.env`: `SMTP_HOST=smtp.gmail.com`, `SMTP_PORT=587`, `SMTP_USERNAME=<the address>`, `SMTP_PASSWORD=<the app password>`. On Railway, set them (and `MAIL_FROM`) as service variables.

The API only sends over TLS (STARTTLS on 587, or TLS from the start on 465). Gmail sends at most about 500 emails a day from a personal account, and only from the account's own address or a verified alias.

## Admin dashboard

`/admin` shows what an operator needs:
- what buyers have paid (GMV), cash at Xendit, money held in escrow, fees earned, what is owed to sellers, and whether the books balance;
- a **needs attention** list: payments that arrived after the order was cancelled (refund the buyer), failed payments, failed or returned payouts, and payouts still open after a day;
- orders, payments and payouts, filterable by status;
- each order's full history and chat, to settle disputes.
- a **Webhooks** tab with the two URLs to paste into the Xendit dashboard (with a copy button), when each webhook last arrived (test deliveries from the dashboard count too), and every status Xendit reported, by webhook or status check. "No webhook received yet" means the dashboard URL or token is not set up.

Registration never creates admins. Promote an existing account instead: `make admin email=you@example.com` locally, or `/app/api promote-admin you@example.com` on the server. The user logs in again to get the new role.

## Realtime chat

Buyer and seller talk on the order page. Messages are sent with a normal `POST` and arrive over a WebSocket.

```
POST /messages ──▶ INSERT + pg_notify (one transaction) ──▶ every API instance (LISTEN)
                                                                │ "order X changed"
browser ◀── WebSocket ◀── SELECT messages after the last one sent ◀┘
```

- **Scales past one server.** Each API instance listens on one dedicated Postgres connection. A message sent to any instance reaches sockets on all of them. The notification only carries the order ID; each socket then reads what is new from the database. So nothing is lost if a notification is missed: after a reconnect, the hub wakes every socket to catch up.
- **No gaps, no duplicates.** The browser reconnects with `after=<last message id>` and backs off up to 15 seconds. The server closes each socket after an hour, so access is checked again.
- **Cross-site WebSocket hijacking.** Browsers send cookies on WebSocket handshakes from any site, and CORS does not cover them. The handshake is refused unless its `Origin` is one of `CORS_ORIGINS`, and a test opens a socket from another origin to prove it.
- **Limits.** Messages are 1 to 2000 characters, at most `CHAT_MESSAGES_PER_MINUTE` (30) per user with a burst of `CHAT_BURST` (10). Only the order's buyer and seller can read or write, and a cancelled order's chat is read-only.
- The socket survives the HTTP server's read and write timeouts (net/http clears them on upgrade); a test holds one open past both. Pings every 25 seconds keep proxies from closing idle sockets.
- `DATABASE_URL` must allow `LISTEN`: use a direct or session-mode connection, not a transaction-mode pooler.

## Escrow, ledger and payouts

Money is tracked in a double-entry ledger: every movement is one transaction whose entries add up to zero, so money is only ever moved, never created or lost. Balances are computed from the entries; no stored balance can drift.

| Account | Kind | Holds |
| ------- | ---- | ----- |
| `platform:cash` | asset | Money in the platform's Xendit balance |
| `platform:escrow` | liability | Buyers' money until they accept the work |
| `platform:fees` | revenue | The platform's cut |
| `platform:payouts_in_transit` | liability | Sellers' money on its way to their bank |
| `seller:<id>` | liability | What the platform owes the seller: their withdrawable balance |

| Event | Debit | Credit |
| ----- | ----- | ------ |
| Order paid | cash | escrow |
| Buyer accepts the work | escrow (amount) | seller (amount − fee), fees (fee) |
| Seller withdraws | seller | payouts in transit |
| Payout arrives | payouts in transit | cash |
| Payout fails | payouts in transit | seller |
| Bank returns a payout | cash | seller |

- **The database enforces the rules.** A deferred constraint trigger refuses to commit any transaction whose entries do not add up to zero, and the ledger tables reject `UPDATE` and `DELETE`: mistakes are corrected with a new transaction, like in accounting.
- **Posted with the business change.** Moving the order to `paid` or `completed` and posting its ledger transaction commit together. A unique index allows each kind of movement once per order or payout, so retries never post twice.
- **The fee is fixed when the order is placed** (`platform_fee` on the order, from `PLATFORM_FEE_BPS`), so a later fee change never alters an existing deal.
- **No overdrafts.** A withdrawal locks the seller's ledger account, checks the balance and reserves the money in one transaction. A test fires concurrent withdrawals and checks that only those the balance covers succeed.
- **Reserve, then send.** The money leaves the balance before Xendit is called. Our payout ID is Xendit's `Idempotency-key`, so a retry after a timeout cannot send money twice. If Xendit refuses the payout, it is marked `failed` and the money returns at once; if the outcome is unknown (timeout, 5xx), it stays `pending` and the reconciler looks it up by reference and resends only if Xendit never got it.
- **Webhooks only say which payout changed.** The API then fetches that payout's status from Xendit, so a forged or replayed webhook cannot move money even with the callback token.
- **Existing data is backfilled.** The migration posts the ledger transactions for orders paid before the ledger existed.

Statuses: `pending` (reserved, not yet accepted by Xendit), `processing`, `succeeded`, `failed` (money returned to the balance), `reversed` (arrived, then returned by the bank; money returned to the balance). `GET /api/v1/admin/ledger` shows every account and whether the books balance.

In development without `XENDIT_PAYOUT_SECRET_KEY`, payouts are simulated and succeed at once. With a test key, Xendit's test mode succeeds for any account; account number `121212` fails with `INVALID_DESTINATION`.

### Set up Xendit payouts (test mode)

1. **Settings → API keys:** create another secret key with write access to Money-out. Put it in `api/.env` as `XENDIT_PAYOUT_SECRET_KEY`. Keeping it separate means the payment key cannot send money.
2. **Settings → Webhooks:** set the **Payouts** URL to `https://<your API>/api/webhooks/xendit/payout`. It uses the same verification token.
3. Restart the API. Sellers withdraw from **Dashboard → Wallet and payouts**.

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
  internal/admin/     admin dashboard endpoints
  internal/chat/      order chat: messages, WebSocket stream, Postgres LISTEN/NOTIFY hub
  internal/jobs/      background job for order deadlines
  internal/ledger/    double-entry ledger: posting rules and balances
  internal/payout/    seller withdrawals: Xendit Payouts client, webhooks, status checks
  internal/db/        generated by sqlc (do not edit)
  internal/middleware/ rate limits, body limit, request IDs, security headers
  internal/httpx/     JSON error helpers
  internal/mail/      email over SMTP (Gmail), or to the log in development
  internal/whatsapp/  WhatsApp codes over Meta's Cloud API, phone number normalizing
  migrations/         goose SQL migrations
  queries/            SQL used by sqlc
web/
  src/app/            pages: /, /login, /register, /verify-email, /dashboard, /dashboard/listings,
                      /listings (search), /listings/[id] (server-rendered for SEO),
                      /orders, /orders/[id], /dashboard/wallet, /admin, /admin/orders/[id]
  src/lib/api.ts      typed API client
```

## Development

```bash
make test                          # backend unit tests
make test-integration              # API tests against a real Postgres (uses the escrow_test database)
make migrate-new name=create_listings
make sqlc                          # after changing queries/*.sql
make admin email=you@example.com   # make a registered user an admin
```

## Security notes

- Passwords are hashed with argon2id (OWASP parameters).
- Sessions are JWTs in an `httpOnly`, `SameSite=Lax` cookie, so page scripts cannot read them. Set `COOKIE_SECURE=true` in production (HTTPS).
- Public registration can only create `buyer` or `seller` accounts, never `admin`.
- Failed logins take about the same time whether or not the email exists, so attackers cannot use timing to find registered emails.
- Email verification links are single-use, expire, and are stored only as SHA-256 hashes. WhatsApp codes expire in minutes, allow five tries, and are stored only as hashes.
