package payout

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"escrow-marketplace/api/internal/db"
	"escrow-marketplace/api/internal/ledger"
)

var (
	ErrInvalidChannel      = errors.New("this bank or e-wallet is not supported")
	ErrInvalidAccount      = errors.New("account number must be 5 to 20 digits")
	ErrInvalidHolderName   = errors.New("account holder name is required (at most 100 characters)")
	ErrInsufficientBalance = errors.New("the amount is more than your available balance")
	ErrUnavailable         = errors.New("payouts are not available right now")
)

// AmountError explains why an amount is outside the allowed range.
type AmountError struct{ Min, Max int64 }

func (e *AmountError) Error() string {
	return fmt.Sprintf("amount must be between %d and %d", e.Min, e.Max)
}

// Outcome says what a provider status did. It is logged, and tests check it.
type Outcome string

const (
	OutcomeProcessing     Outcome = "processing"
	OutcomeSucceeded      Outcome = "succeeded"
	OutcomeFailed         Outcome = "failed"
	OutcomeReversed       Outcome = "reversed"
	OutcomeDuplicate      Outcome = "duplicate"       // this status was already processed
	OutcomeNoChange       Outcome = "no_change"       // e.g. an unknown status, or FAILED after SUCCEEDED
	OutcomeUnknownPayout  Outcome = "unknown_payout"  // not one of our payouts
	OutcomeAmountMismatch Outcome = "amount_mismatch" // never trusted: needs a person to look
)

type Service struct {
	pool      *pgxpool.Pool
	q         *db.Queries
	provider  Provider
	minPayout int64
}

func NewService(pool *pgxpool.Pool, provider Provider, minPayout int64) *Service {
	return &Service{pool: pool, q: db.New(pool), provider: provider, minPayout: minPayout}
}

func (s *Service) MinPayout() int64 { return s.minPayout }

// Enabled reports whether sellers can withdraw. Balances work either way.
func (s *Service) Enabled() bool { return s.provider != nil }

type RequestInput struct {
	Amount            int64
	ChannelCode       string
	AccountNumber     string
	AccountHolderName string
}

var accountNumberRe = regexp.MustCompile(`^[0-9]{5,20}$`)

// Request takes money out of the seller's balance and sends it to their account.
// The balance is reserved before the provider is called, so a crash in
// between can never pay out money the seller no longer has.
func (s *Service) Request(ctx context.Context, sellerID uuid.UUID, in RequestInput) (db.Payout, error) {
	if s.provider == nil {
		return db.Payout{}, ErrUnavailable
	}
	ch, ok := findChannel(in.ChannelCode)
	if !ok {
		return db.Payout{}, ErrInvalidChannel
	}
	if lo := max(ch.Min, s.minPayout); in.Amount < lo || in.Amount > ch.Max {
		return db.Payout{}, &AmountError{Min: lo, Max: ch.Max}
	}
	account := strings.TrimSpace(in.AccountNumber)
	if !accountNumberRe.MatchString(account) {
		return db.Payout{}, ErrInvalidAccount
	}
	holder := strings.Join(strings.Fields(in.AccountHolderName), " ")
	if holder == "" || len([]rune(holder)) > 100 {
		return db.Payout{}, ErrInvalidHolderName
	}

	var p db.Payout
	err := s.inTx(ctx, func(q *db.Queries) error {
		var err error
		p, err = q.CreatePayout(ctx, db.CreatePayoutParams{
			SellerID: sellerID, Amount: in.Amount, ChannelCode: ch.Code,
			AccountNumber: account, AccountHolderName: holder, Provider: s.provider.Name(),
		})
		if err != nil {
			return err
		}
		return ledger.ReservePayout(ctx, q, p)
	})
	if errors.Is(err, ledger.ErrInsufficientBalance) {
		return db.Payout{}, ErrInsufficientBalance
	}
	if err != nil {
		return db.Payout{}, err
	}
	return s.submit(ctx, p)
}

// submit sends a reserved payout to the provider. Our payout ID is the
// idempotency key, so calling it again for the same payout is safe.
func (s *Service) submit(ctx context.Context, p db.Payout) (db.Payout, error) {
	t, err := s.provider.CreatePayout(ctx, Request{
		ReferenceID:       p.ID.String(),
		ChannelCode:       p.ChannelCode,
		AccountNumber:     p.AccountNumber,
		AccountHolderName: p.AccountHolderName,
		Amount:            p.Amount,
	})
	if errors.Is(err, ErrDuplicate) {
		var found *Transfer
		if found, err = s.provider.FindPayout(ctx, p.ID.String()); err == nil && found != nil {
			t = *found
		} else if err == nil {
			err = fmt.Errorf("%w: duplicate reported but not found", ErrProvider)
		}
	}
	var rejected *RejectedError
	switch {
	case errors.As(err, &rejected):
		slog.Warn("payout rejected", "payout_id", p.ID, "code", rejected.Code, "message", rejected.Message)
		return s.reject(ctx, p.ID, rejected.Code)
	case err != nil:
		// Unknown outcome: keep it pending. The reconciler asks the provider later.
		slog.Error("submitting payout", "payout_id", p.ID, "err", err)
		return p, nil
	}
	if _, err := s.Apply(ctx, t, "create"); err != nil {
		return p, err
	}
	return s.q.GetPayout(ctx, p.ID)
}

// reject marks a payout the provider refused as failed and returns the money.
func (s *Service) reject(ctx context.Context, id uuid.UUID, code string) (db.Payout, error) {
	var p db.Payout
	err := s.inTx(ctx, func(q *db.Queries) error {
		var err error
		if p, err = q.LockPayout(ctx, id); err != nil {
			return err
		}
		if p.Status != StatusPending {
			return nil // a status check got there first
		}
		if err := ledger.FailPayout(ctx, q, p); err != nil {
			return err
		}
		p, err = q.UpdatePayout(ctx, db.UpdatePayoutParams{ID: id, Status: StatusFailed, FailureCode: &code})
		return err
	})
	return p, err
}

// Apply records a status the provider reported and moves the money to match.
// Every status is processed at most once per payout, and an older status
// never overwrites a newer one.
func (s *Service) Apply(ctx context.Context, t Transfer, source string) (Outcome, error) {
	id, err := uuid.Parse(t.ReferenceID)
	if err != nil {
		slog.Warn("payout status for unknown reference", "provider_ref", t.ID, "reference_id", t.ReferenceID)
		return OutcomeUnknownPayout, nil
	}
	var outcome Outcome
	err = s.inTx(ctx, func(q *db.Queries) error {
		var err error
		outcome, err = s.apply(ctx, q, id, t, source)
		return err
	})
	if err != nil {
		return "", err
	}
	log := slog.Info
	if outcome == OutcomeAmountMismatch || outcome == OutcomeUnknownPayout || outcome == OutcomeReversed {
		log = slog.Warn
	}
	log("payout notification", "outcome", outcome, "source", source,
		"payout_id", id, "provider_ref", t.ID, "status", t.Status, "failure_code", t.FailureCode)
	return outcome, nil
}

func (s *Service) apply(ctx context.Context, q *db.Queries, id uuid.UUID, t Transfer, source string) (Outcome, error) {
	p, err := q.LockPayout(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return OutcomeUnknownPayout, nil
	}
	if err != nil {
		return "", err
	}
	if p.ProviderRef != nil && *p.ProviderRef != t.ID {
		return OutcomeUnknownPayout, nil // another provider payout claims our reference
	}
	if t.Amount != p.Amount {
		return OutcomeAmountMismatch, nil
	}

	payload := t.Raw
	if len(payload) == 0 {
		payload, _ = json.Marshal(map[string]string{"id": t.ID, "status": t.Status})
	}
	if _, err := q.InsertPayoutEvent(ctx, db.InsertPayoutEventParams{
		PayoutID: p.ID, Status: t.Status, Source: source, Payload: payload,
	}); errors.Is(err, pgx.ErrNoRows) {
		return OutcomeDuplicate, nil
	} else if err != nil {
		return "", err
	}

	next, ok := localStatus(t.Status)
	if !ok {
		return OutcomeNoChange, nil
	}

	var outcome Outcome
	switch {
	case next == StatusProcessing && p.Status == StatusPending:
		outcome = OutcomeProcessing
	case next == StatusSucceeded && open(p.Status):
		outcome = OutcomeSucceeded
		err = ledger.SettlePayout(ctx, q, p)
	case next == StatusFailed && open(p.Status):
		outcome = OutcomeFailed
		err = ledger.FailPayout(ctx, q, p)
	case next == StatusReversed && (open(p.Status) || p.Status == StatusSucceeded):
		// A reversal seen without the success before it still settles first
		// (a no-op if it already did), so the ledger shows the money leave and come back.
		outcome = OutcomeReversed
		if err = ledger.SettlePayout(ctx, q, p); err == nil {
			err = ledger.ReversePayout(ctx, q, p)
		}
	default:
		if p.ProviderRef == nil {
			_, err = q.UpdatePayout(ctx, db.UpdatePayoutParams{ID: p.ID, Status: p.Status, ProviderRef: &t.ID})
		}
		return OutcomeNoChange, err
	}
	if err != nil {
		return "", err
	}

	var failure *string
	if t.FailureCode != "" {
		failure = &t.FailureCode
	}
	_, err = q.UpdatePayout(ctx, db.UpdatePayoutParams{
		ID: p.ID, Status: next, ProviderRef: &t.ID, FailureCode: failure, EstimatedArrivalAt: t.EstimatedArrival,
	})
	return outcome, err
}

func open(status string) bool { return status == StatusPending || status == StatusProcessing }

// HandleWebhook fetches the payout's current status from the provider and applies it.
func (s *Service) HandleWebhook(ctx context.Context, providerID string) (Outcome, error) {
	if s.provider == nil {
		return "", ErrUnavailable
	}
	t, err := s.provider.GetPayout(ctx, providerID)
	if errors.Is(err, ErrNoSuchPayout) {
		return OutcomeUnknownPayout, nil // e.g. the dashboard's test webhook
	}
	if err != nil {
		return "", err
	}
	return s.Apply(ctx, t, "webhook")
}

func (s *Service) ListForSeller(ctx context.Context, sellerID uuid.UUID) ([]db.Payout, error) {
	return s.q.ListPayoutsForSeller(ctx, sellerID)
}

// Wallet is a seller's money at a glance.
type Wallet struct {
	Available int64 `json:"available"`  // can be withdrawn now
	InEscrow  int64 `json:"in_escrow"`  // from paid orders the buyer has not accepted yet, after fees
	InTransit int64 `json:"in_transit"` // payouts on their way
	PaidOut   int64 `json:"paid_out"`   // payouts that arrived
}

func (s *Service) Wallet(ctx context.Context, sellerID uuid.UUID) (Wallet, error) {
	var w Wallet
	var err error
	if w.Available, err = ledger.SellerBalance(ctx, s.q, sellerID); err != nil {
		return w, err
	}
	if w.InEscrow, err = s.q.SellerEscrowedEarnings(ctx, sellerID); err != nil {
		return w, err
	}
	totals, err := s.q.SellerPayoutTotals(ctx, sellerID)
	w.InTransit, w.PaidOut = totals.InTransit, totals.PaidOut
	return w, err
}

func (s *Service) Entries(ctx context.Context, sellerID uuid.UUID) ([]db.ListUserLedgerEntriesRow, error) {
	return s.q.ListUserLedgerEntries(ctx, &sellerID)
}

func (s *Service) LedgerBalances(ctx context.Context) ([]db.ListLedgerBalancesRow, error) {
	return s.q.ListLedgerBalances(ctx)
}

// Reconcile asks the provider about payouts that have not changed for a
// while: it covers lost webhooks, and creations whose outcome was unknown.
func (s *Service) Reconcile(ctx context.Context, olderThan time.Duration) error {
	open, err := s.q.ListPayoutsToReconcile(ctx, time.Now().Add(-olderThan))
	if err != nil {
		return err
	}
	for _, p := range open {
		if err := s.reconcileOne(ctx, p); err != nil {
			slog.Error("reconciling payout", "payout_id", p.ID, "err", err)
		}
	}
	return nil
}

func (s *Service) reconcileOne(ctx context.Context, p db.Payout) error {
	if p.ProviderRef != nil {
		t, err := s.provider.GetPayout(ctx, *p.ProviderRef)
		if err != nil {
			return err
		}
		_, err = s.Apply(ctx, t, "status_check")
		return err
	}
	// The provider never answered our create. Did it get it?
	found, err := s.provider.FindPayout(ctx, p.ID.String())
	if err != nil {
		return err
	}
	if found != nil {
		_, err = s.Apply(ctx, *found, "status_check")
		return err
	}
	_, err = s.submit(ctx, p) // it did not: send it again, same idempotency key
	return err
}

// RunReconciler calls Reconcile every interval until ctx is cancelled.
func (s *Service) RunReconciler(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := s.Reconcile(ctx, interval); err != nil {
				slog.Error("payout reconciliation", "err", err)
			}
		}
	}
}

func (s *Service) inTx(ctx context.Context, fn func(q *db.Queries) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after Commit
	if err := fn(s.q.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// recordReceipt notes that a genuine payout webhook arrived, even one that
// changes nothing, such as a dashboard test. It only feeds the admin console,
// so a failure must not stop the webhook from being processed.
func (s *Service) recordReceipt(ctx context.Context) {
	if err := s.q.RecordPayoutWebhookReceipt(ctx); err != nil {
		slog.Warn("recording payout webhook receipt", "err", err)
	}
}
