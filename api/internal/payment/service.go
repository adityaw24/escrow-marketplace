package payment

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"escrow-marketplace/api/internal/db"
	"escrow-marketplace/api/internal/order"
)

const (
	StatusPending        = "pending"
	StatusPaid           = "paid"
	StatusExpired        = "expired"
	StatusFailed         = "failed"
	StatusRefundRequired = "refund_required"
)

var (
	ErrNotFound          = errors.New("order not found")
	ErrNotBuyer          = errors.New("only the buyer can pay for this order")
	ErrNotPayable        = errors.New("this order is not waiting for payment")
	ErrPaymentInProgress = errors.New("a payment is already being created for this order, try again in a moment")
)

// Outcome says what a provider notification did. It is logged, and tests check it.
type Outcome string

const (
	OutcomePaid           Outcome = "paid"
	OutcomeExpired        Outcome = "expired"
	OutcomeDuplicate      Outcome = "duplicate"       // this status was already processed
	OutcomeNoChange       Outcome = "no_change"       // e.g. PENDING, or EXPIRED after PAID
	OutcomeUnknownPayment Outcome = "unknown_payment" // not one of our payments
	OutcomeAmountMismatch Outcome = "amount_mismatch" // paid amount differs: never mark as paid
	OutcomeRefundRequired Outcome = "refund_required" // paid, but the order no longer accepts payment
)

// RefreshGap is how often Refresh asks the provider about one payment. Pages
// that poll faster get the stored status in between.
const RefreshGap = 3 * time.Second

type Service struct {
	pool            *pgxpool.Pool
	q               *db.Queries
	provider        Provider
	webURL          string
	invoiceDuration time.Duration

	mu          sync.Mutex
	lastRefresh map[uuid.UUID]time.Time // payment ID: last provider check made by Refresh
}

func NewService(pool *pgxpool.Pool, provider Provider, webURL string, invoiceDuration time.Duration) *Service {
	return &Service{
		pool: pool, q: db.New(pool), provider: provider,
		webURL: strings.TrimRight(webURL, "/"), invoiceDuration: invoiceDuration,
		lastRefresh: map[uuid.UUID]time.Time{},
	}
}

// Checkout returns a payment page for the order: the open one if it is still
// usable, otherwise a new invoice. Repeated clicks never create two invoices.
func (s *Service) Checkout(ctx context.Context, orderID, userID uuid.UUID) (db.Payment, error) {
	o, err := s.q.GetOrder(ctx, orderID)
	if errors.Is(err, pgx.ErrNoRows) {
		return db.Payment{}, ErrNotFound
	}
	if err != nil {
		return db.Payment{}, err
	}
	party, ok := order.PartyOf(o, userID)
	if !ok {
		return db.Payment{}, ErrNotFound
	}
	if party != order.PartyBuyer {
		return db.Payment{}, ErrNotBuyer
	}
	if order.Status(o.Status) != order.StatusPendingPayment {
		return db.Payment{}, ErrNotPayable
	}

	if open, err := s.q.GetPendingPaymentForOrder(ctx, o.ID); err == nil {
		switch {
		case open.CheckoutUrl != nil && (open.ExpiresAt == nil || time.Until(*open.ExpiresAt) > time.Minute):
			return open, nil // still usable: send the buyer back to the same page
		case open.CheckoutUrl == nil && time.Since(open.CreatedAt) < time.Minute:
			return db.Payment{}, ErrPaymentInProgress // another request is creating it right now
		default:
			// Expired, about to expire, or a creation that never finished: close it and start over.
			reason := "replaced by a new invoice"
			if _, err := s.q.UpdatePaymentStatus(ctx, db.UpdatePaymentStatusParams{
				ID: open.ID, Status: StatusExpired, FailureReason: &reason,
			}); err != nil {
				return db.Payment{}, err
			}
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return db.Payment{}, err
	}

	// The amount always comes from the order in the database, never from the client.
	p, err := s.q.CreatePayment(ctx, db.CreatePaymentParams{OrderID: o.ID, Provider: s.provider.Name(), Amount: o.Amount})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return db.Payment{}, ErrPaymentInProgress // lost a race with a concurrent click
	}
	if err != nil {
		return db.Payment{}, err
	}

	email, err := s.q.GetUserEmail(ctx, o.BuyerID)
	if err != nil {
		return db.Payment{}, err
	}
	// Xendit sends the buyer back to a page that confirms the payment with
	// Refresh, so the buyer does not have to wait for the webhook.
	returnURL := fmt.Sprintf("%s/orders/%s/payment/return", s.webURL, o.ID)
	inv, err := s.provider.CreateInvoice(ctx, InvoiceRequest{
		ExternalID:  p.ID.String(), // lets every notification find this payment
		Amount:      p.Amount,
		PayerEmail:  email,
		Description: o.Title,
		Duration:    s.invoiceDuration,
		SuccessURL:  returnURL + "?result=success",
		FailureURL:  returnURL + "?result=failed",
	})
	if err != nil {
		reason := "could not create invoice"
		if _, uerr := s.q.UpdatePaymentStatus(ctx, db.UpdatePaymentStatusParams{
			ID: p.ID, Status: StatusFailed, FailureReason: &reason,
		}); uerr != nil {
			slog.Error("marking payment failed", "payment_id", p.ID, "err", uerr)
		}
		return db.Payment{}, err
	}
	return s.q.AttachPaymentInvoice(ctx, db.AttachPaymentInvoiceParams{
		ID: p.ID, ProviderRef: &inv.ID, CheckoutUrl: &inv.CheckoutURL, ExpiresAt: inv.ExpiresAt,
	})
}

// Latest returns the order's most recent payment, or nil, for its buyer or seller.
func (s *Service) Latest(ctx context.Context, orderID, userID uuid.UUID) (*db.Payment, error) {
	o, err := s.q.GetOrder(ctx, orderID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if _, ok := order.PartyOf(o, userID); !ok {
		return nil, ErrNotFound
	}
	p, err := s.q.GetLatestPaymentForOrder(ctx, o.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// Refresh is Latest, but an open payment is first checked with the provider,
// as the reconciler would. It is the fallback for a webhook that is late or
// lost, used when the buyer comes back from the payment page. A provider error
// is logged and the stored status returned: the webhook or the reconciler will
// still settle the payment.
func (s *Service) Refresh(ctx context.Context, orderID, userID uuid.UUID) (*db.Payment, error) {
	p, err := s.Latest(ctx, orderID, userID)
	if err != nil || p == nil || p.Status != StatusPending || p.ProviderRef == nil || !s.claimRefresh(p.ID) {
		return p, err
	}
	inv, err := s.provider.GetInvoice(ctx, *p.ProviderRef)
	if err != nil {
		slog.Warn("refreshing payment status", "payment_id", p.ID, "err", err)
		return p, nil
	}
	if _, err := s.Apply(ctx, inv, "status_check"); err != nil {
		return nil, err
	}
	return s.Latest(ctx, orderID, userID)
}

// claimRefresh reports whether payment id may be checked with the provider
// now, at most once per RefreshGap, and records the check.
func (s *Service) claimRefresh(id uuid.UUID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if last, ok := s.lastRefresh[id]; ok && now.Sub(last) < RefreshGap {
		return false
	}
	if len(s.lastRefresh) >= 1024 {
		for k, t := range s.lastRefresh {
			if now.Sub(t) >= RefreshGap {
				delete(s.lastRefresh, k)
			}
		}
	}
	s.lastRefresh[id] = now
	return true
}

// Apply processes a provider notification (a webhook, or a status check)
// in one transaction: record it, lock the payment, and update the payment and
// the order together. Running it twice with the same status changes nothing.
func (s *Service) Apply(ctx context.Context, inv Invoice, source string) (Outcome, error) {
	var outcome Outcome
	err := s.inTx(ctx, func(q *db.Queries) error {
		var err error
		outcome, err = s.apply(ctx, q, inv, source)
		return err
	})
	if err != nil {
		return "", err
	}
	log := slog.Info
	if outcome == OutcomeAmountMismatch || outcome == OutcomeRefundRequired || outcome == OutcomeUnknownPayment {
		log = slog.Warn
	}
	log("payment notification", "outcome", outcome, "source", source,
		"invoice_id", inv.ID, "external_id", inv.ExternalID, "status", inv.Status)
	return outcome, nil
}

func (s *Service) apply(ctx context.Context, q *db.Queries, inv Invoice, source string) (Outcome, error) {
	if _, err := q.InsertPaymentEvent(ctx, db.InsertPaymentEventParams{
		Provider: s.provider.Name(), ProviderRef: inv.ID, Status: string(inv.Status),
		Source: source, Payload: inv.Raw,
	}); errors.Is(err, pgx.ErrNoRows) {
		return OutcomeDuplicate, nil
	} else if err != nil {
		return "", err
	}

	paymentID, err := uuid.Parse(inv.ExternalID)
	if err != nil {
		return OutcomeUnknownPayment, nil
	}
	p, err := q.LockPayment(ctx, paymentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return OutcomeUnknownPayment, nil
	}
	if err != nil {
		return "", err
	}
	if p.ProviderRef != nil && *p.ProviderRef != inv.ID {
		return OutcomeUnknownPayment, nil // our ID, but a different invoice: do not trust it
	}

	switch inv.Status {
	case InvoicePaid, InvoiceSettled:
		if p.Status == StatusPaid || p.Status == StatusRefundRequired {
			return OutcomeNoChange, nil // SETTLED after PAID, for example
		}
		paid := inv.PaidAmount
		if paid == 0 {
			paid = inv.Amount
		}
		if paid != p.Amount {
			reason := fmt.Sprintf("paid %d, expected %d", paid, p.Amount)
			_, err := q.UpdatePaymentStatus(ctx, db.UpdatePaymentStatusParams{ID: p.ID, Status: StatusFailed, FailureReason: &reason})
			return OutcomeAmountMismatch, err
		}

		method := nonEmpty(inv.PaymentMethod)
		note := "Paid via " + s.provider.Name()
		if method != nil {
			note += " (" + *method + ")"
		}
		_, err := order.PerformWith(ctx, q, p.OrderID, order.Actor{System: true}, order.ActionPay, note)
		if errors.Is(err, order.ErrInvalidTransition) {
			// The money arrived but the order was cancelled meanwhile: flag it for a refund.
			reason := "order no longer awaiting payment"
			_, err := q.UpdatePaymentStatus(ctx, db.UpdatePaymentStatusParams{
				ID: p.ID, Status: StatusRefundRequired, PaymentMethod: method, PaidAt: inv.PaidAt, FailureReason: &reason,
			})
			return OutcomeRefundRequired, err
		}
		if err != nil {
			return "", err
		}
		paidAt := inv.PaidAt
		if paidAt == nil {
			now := time.Now()
			paidAt = &now
		}
		_, err = q.UpdatePaymentStatus(ctx, db.UpdatePaymentStatusParams{ID: p.ID, Status: StatusPaid, PaymentMethod: method, PaidAt: paidAt})
		return OutcomePaid, err

	case InvoiceExpired:
		if p.Status != StatusPending {
			return OutcomeNoChange, nil
		}
		_, err := q.UpdatePaymentStatus(ctx, db.UpdatePaymentStatusParams{ID: p.ID, Status: StatusExpired})
		return OutcomeExpired, err

	default:
		return OutcomeNoChange, nil
	}
}

// Reconcile asks the provider about open payments that have had time to get
// a webhook. It covers lost webhooks, and local development without a public URL.
func (s *Service) Reconcile(ctx context.Context, olderThan time.Duration) error {
	open, err := s.q.ListPaymentsToReconcile(ctx, time.Now().Add(-olderThan))
	if err != nil {
		return err
	}
	for _, p := range open {
		inv, err := s.provider.GetInvoice(ctx, *p.ProviderRef)
		if err != nil {
			slog.Error("checking payment status", "payment_id", p.ID, "err", err)
			continue
		}
		if _, err := s.Apply(ctx, inv, "status_check"); err != nil {
			slog.Error("applying payment status", "payment_id", p.ID, "err", err)
		}
	}
	return nil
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
				slog.Error("payment reconciliation", "err", err)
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

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// recordReceipt notes that a genuine invoice webhook arrived, even one that
// changes nothing, such as a dashboard test. It only feeds the admin console,
// so a failure must not stop the webhook from being processed.
func (s *Service) recordReceipt(ctx context.Context) {
	if err := s.q.RecordInvoiceWebhookReceipt(ctx); err != nil {
		slog.Warn("recording invoice webhook receipt", "err", err)
	}
}
