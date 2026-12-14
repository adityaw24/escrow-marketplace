// Package ledger records every movement of money as a double-entry
// transaction: each one debits and credits accounts by the same total, so
// money is never created or lost, only moved. Balances are always computed
// from the entries; nothing stores a balance that could drift.
//
// Posting functions take the caller's *db.Queries so they commit or roll
// back together with the business change that caused them (an order being
// paid, a payout being requested). Each movement is posted at most once per
// order or payout, so retries are safe.
package ledger

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"escrow-marketplace/api/internal/db"
)

// Platform accounts.
const (
	Cash             = "platform:cash"               // asset: money held at the payment provider
	Escrow           = "platform:escrow"             // liability: buyers' money until they accept the work
	Fees             = "platform:fees"               // revenue: the platform's cut
	PayoutsInTransit = "platform:payouts_in_transit" // liability: sellers' money on its way to their bank
)

type Kind string

const (
	KindPaymentCaptured Kind = "payment_captured"
	KindEscrowReleased  Kind = "escrow_released"
	KindPayoutRequested Kind = "payout_requested"
	KindPayoutSucceeded Kind = "payout_succeeded"
	KindPayoutFailed    Kind = "payout_failed"
	KindPayoutReversed  Kind = "payout_reversed"
)

var ErrInsufficientBalance = errors.New("insufficient balance")

type account struct {
	code   string
	kind   string // asset, liability or revenue
	userID *uuid.UUID
}

func platform(code string) account {
	kind := "liability"
	switch code {
	case Cash:
		kind = "asset"
	case Fees:
		kind = "revenue"
	}
	return account{code: code, kind: kind}
}

func seller(id uuid.UUID) account {
	return account{code: "seller:" + id.String(), kind: "liability", userID: &id}
}

// line is one side of a transaction: positive debits the account, negative credits it.
type line struct {
	account account
	amount  int64
}

// CapturePayment moves a buyer's payment into escrow.
func CapturePayment(ctx context.Context, q *db.Queries, o db.Order) error {
	return post(ctx, q, KindPaymentCaptured, &o.ID, nil,
		line{platform(Cash), o.Amount},
		line{platform(Escrow), -o.Amount},
	)
}

// ReleaseEscrow pays the seller when the buyer accepts the work, minus the platform fee.
func ReleaseEscrow(ctx context.Context, q *db.Queries, o db.Order) error {
	lines := []line{
		{platform(Escrow), o.Amount},
		{seller(o.SellerID), -(o.Amount - o.PlatformFee)},
	}
	if o.PlatformFee > 0 {
		lines = append(lines, line{platform(Fees), -o.PlatformFee})
	}
	return post(ctx, q, KindEscrowReleased, &o.ID, nil, lines...)
}

// ReservePayout takes a payout out of the seller's balance, refusing to go
// below zero. It locks the seller's account until the caller's transaction
// ends, so concurrent payouts cannot spend the same money twice.
func ReservePayout(ctx context.Context, q *db.Queries, p db.Payout) error {
	acct := seller(p.SellerID)
	id, err := accountID(ctx, q, acct)
	if err != nil {
		return err
	}
	if err := q.LockLedgerAccount(ctx, id); err != nil {
		return err
	}
	sum, err := q.LedgerAccountSum(ctx, id)
	if err != nil {
		return err
	}
	if -sum < p.Amount {
		return ErrInsufficientBalance
	}
	return post(ctx, q, KindPayoutRequested, nil, &p.ID,
		line{acct, p.Amount},
		line{platform(PayoutsInTransit), -p.Amount},
	)
}

// SettlePayout records that the money left the platform's provider balance.
func SettlePayout(ctx context.Context, q *db.Queries, p db.Payout) error {
	return post(ctx, q, KindPayoutSucceeded, nil, &p.ID,
		line{platform(PayoutsInTransit), p.Amount},
		line{platform(Cash), -p.Amount},
	)
}

// FailPayout returns a payout that never went out to the seller's balance.
func FailPayout(ctx context.Context, q *db.Queries, p db.Payout) error {
	return post(ctx, q, KindPayoutFailed, nil, &p.ID,
		line{platform(PayoutsInTransit), p.Amount},
		line{seller(p.SellerID), -p.Amount},
	)
}

// ReversePayout returns a payout the bank sent back after it succeeded.
func ReversePayout(ctx context.Context, q *db.Queries, p db.Payout) error {
	return post(ctx, q, KindPayoutReversed, nil, &p.ID,
		line{platform(Cash), p.Amount},
		line{seller(p.SellerID), -p.Amount},
	)
}

// SellerBalance is what the platform owes the seller right now: money they can withdraw.
func SellerBalance(ctx context.Context, q *db.Queries, sellerID uuid.UUID) (int64, error) {
	sum, err := q.UserLedgerSum(ctx, &sellerID)
	return -sum, err // a liability: credits are what we owe
}

// Balance converts an account's raw sum (debits minus credits) to its
// natural sign: positive means money held (asset) or owed (liability) or earned (revenue).
func Balance(kind string, sum int64) int64 {
	if kind == "asset" {
		return sum
	}
	return -sum
}

// post writes one balanced transaction. If this movement was already posted
// for the order or payout, it does nothing.
func post(ctx context.Context, q *db.Queries, kind Kind, orderID, payoutID *uuid.UUID, lines ...line) error {
	var total int64
	for _, l := range lines {
		if l.amount == 0 {
			return fmt.Errorf("ledger: zero amount on %s for %s", l.account.code, kind)
		}
		total += l.amount
	}
	if total != 0 {
		return fmt.Errorf("ledger: %s does not balance (off by %d)", kind, total)
	}

	txID, err := q.InsertLedgerTransaction(ctx, db.InsertLedgerTransactionParams{
		Kind: string(kind), OrderID: orderID, PayoutID: payoutID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // already posted
	}
	if err != nil {
		return err
	}
	for _, l := range lines {
		id, err := accountID(ctx, q, l.account)
		if err != nil {
			return err
		}
		if err := q.InsertLedgerEntry(ctx, db.InsertLedgerEntryParams{
			TransactionID: txID, AccountID: id, Amount: l.amount,
		}); err != nil {
			return err
		}
	}
	return nil
}

// accountID finds an account, creating it on first use. It takes no lock, so
// posts to busy platform accounts do not wait on each other.
func accountID(ctx context.Context, q *db.Queries, a account) (int64, error) {
	id, err := q.GetLedgerAccountID(ctx, a.code)
	if !errors.Is(err, pgx.ErrNoRows) {
		return id, err
	}
	id, err = q.CreateLedgerAccount(ctx, db.CreateLedgerAccountParams{Code: a.code, Kind: a.kind, UserID: a.userID})
	if errors.Is(err, pgx.ErrNoRows) {
		return q.GetLedgerAccountID(ctx, a.code) // created concurrently
	}
	return id, err
}
