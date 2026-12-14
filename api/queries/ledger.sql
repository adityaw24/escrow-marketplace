-- name: GetLedgerAccountID :one
SELECT id FROM ledger_accounts WHERE code = $1;

-- name: CreateLedgerAccount :one
-- Returns no row when a concurrent transaction created the account first.
INSERT INTO ledger_accounts (code, kind, user_id)
VALUES ($1, $2, $3)
ON CONFLICT (code) DO NOTHING
RETURNING id;

-- name: LockLedgerAccount :exec
-- Serializes withdrawals from one account, so two payouts cannot both spend the same balance.
SELECT id FROM ledger_accounts WHERE id = $1 FOR UPDATE;

-- name: InsertLedgerTransaction :one
-- Returns no row when this movement was already posted for the order or payout.
INSERT INTO ledger_transactions (kind, order_id, payout_id)
VALUES ($1, $2, $3)
ON CONFLICT DO NOTHING
RETURNING id;

-- name: InsertLedgerEntry :exec
INSERT INTO ledger_entries (transaction_id, account_id, amount)
VALUES ($1, $2, $3);

-- name: LedgerAccountSum :one
-- Debits minus credits. Negate it for liability and revenue accounts.
SELECT COALESCE(SUM(amount), 0)::BIGINT FROM ledger_entries WHERE account_id = $1;

-- name: UserLedgerSum :one
SELECT COALESCE(SUM(e.amount), 0)::BIGINT
FROM ledger_entries e
JOIN ledger_accounts a ON a.id = e.account_id
WHERE a.user_id = $1;

-- name: ListUserLedgerEntries :many
SELECT e.id, e.amount, t.kind, t.order_id, t.payout_id, t.created_at, o.title AS order_title
FROM ledger_entries e
JOIN ledger_accounts a ON a.id = e.account_id
JOIN ledger_transactions t ON t.id = e.transaction_id
LEFT JOIN orders o ON o.id = t.order_id
WHERE a.user_id = $1
ORDER BY e.id DESC
LIMIT 100;

-- name: ListLedgerBalances :many
SELECT a.code, a.kind, COALESCE(SUM(e.amount), 0)::BIGINT AS sum
FROM ledger_accounts a
LEFT JOIN ledger_entries e ON e.account_id = a.id
GROUP BY a.id
ORDER BY a.code;

-- name: SellerEscrowedEarnings :one
-- What the seller will receive from orders that are paid but not yet accepted.
SELECT COALESCE(SUM(amount - platform_fee), 0)::BIGINT
FROM orders
WHERE seller_id = $1 AND status IN ('paid', 'in_progress', 'delivered');
