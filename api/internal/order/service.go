package order

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"escrow-marketplace/api/internal/db"
	"escrow-marketplace/api/internal/ledger"
)

var (
	// ErrNotFound also covers orders the user is not part of, so order IDs cannot be probed.
	ErrNotFound           = errors.New("order not found")
	ErrListingUnavailable = errors.New("this service is not available for ordering")
	ErrOwnListing         = errors.New("you cannot order your own service")
	ErrNoteRequired       = errors.New("a note is required for this action")
	// ErrConflict means another request changed the order between our read and our write.
	ErrConflict = errors.New("the order was changed by someone else, reload and try again")
)

type Service struct {
	pool     *pgxpool.Pool
	q        *db.Queries
	settings Settings
}

// Settings are the marketplace's terms for new and running orders.
type Settings struct {
	// FeeBPS is the platform's cut in basis points (500 = 5%), fixed on each new order.
	FeeBPS int64
	// PaymentWindow is how long an order waits for payment before it is cancelled.
	PaymentWindow time.Duration
	// AutoAcceptAfter is how long a delivery waits for the buyer before it is accepted for them.
	AutoAcceptAfter time.Duration
}

func NewService(pool *pgxpool.Pool, settings Settings) *Service {
	return &Service{pool: pool, q: db.New(pool), settings: settings}
}

// PlatformFee is the platform's cut of amount, rounded down to whole rupiah.
func PlatformFee(amount, feeBPS int64) int64 {
	return amount * feeBPS / 10_000
}

// Actor is who performs an action. System actors (payment webhooks, jobs) have no user.
type Actor struct {
	UserID uuid.UUID
	System bool
}

func (a Actor) id() *uuid.UUID {
	if a.System {
		return nil
	}
	return &a.UserID
}

// PartyOf returns the user's role in the order, or false if they are not part of it.
func PartyOf(o db.Order, userID uuid.UUID) (Party, bool) {
	switch userID {
	case o.BuyerID:
		return PartyBuyer, true
	case o.SellerID:
		return PartySeller, true
	}
	return "", false
}

func (s *Service) Create(ctx context.Context, buyerID, listingID uuid.UUID, requirements string) (db.Order, error) {
	var created db.Order
	err := s.inTx(ctx, func(q *db.Queries) error {
		l, err := q.GetListingForOrder(ctx, listingID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrListingUnavailable
		}
		if err != nil {
			return err
		}
		if l.SellerID == buyerID {
			return ErrOwnListing
		}
		// Title, price and delivery time are copied from the database, never taken from the client.
		created, err = q.CreateOrder(ctx, db.CreateOrderParams{
			ListingID:    l.ID,
			BuyerID:      buyerID,
			SellerID:     l.SellerID,
			Title:        l.Title,
			Amount:       l.Price,
			PlatformFee:  PlatformFee(l.Price, s.settings.FeeBPS),
			DeliveryDays: l.DeliveryDays,
			Requirements: strings.TrimSpace(requirements),
		})
		if err != nil {
			return err
		}
		return q.InsertOrderEvent(ctx, db.InsertOrderEventParams{
			OrderID:  created.ID,
			ActorID:  &buyerID,
			Action:   "create",
			ToStatus: string(StatusPendingPayment),
		})
	})
	return created, err
}

// GetForUser returns the order only if userID is its buyer or seller.
func (s *Service) GetForUser(ctx context.Context, orderID, userID uuid.UUID) (db.Order, Party, error) {
	o, err := s.q.GetOrder(ctx, orderID)
	if errors.Is(err, pgx.ErrNoRows) {
		return o, "", ErrNotFound
	}
	if err != nil {
		return o, "", err
	}
	party, ok := PartyOf(o, userID)
	if !ok {
		return db.Order{}, "", ErrNotFound
	}
	return o, party, nil
}

func (s *Service) Events(ctx context.Context, orderID uuid.UUID) ([]db.ListOrderEventsRow, error) {
	return s.q.ListOrderEvents(ctx, orderID)
}

func (s *Service) ListForUser(ctx context.Context, userID uuid.UUID) ([]db.Order, error) {
	return s.q.ListOrdersForUser(ctx, userID)
}

// Perform applies an action through the state machine and records it in the order's history.
func (s *Service) Perform(ctx context.Context, orderID uuid.UUID, actor Actor, action Action, note string) (db.Order, error) {
	var updated db.Order
	err := s.inTx(ctx, func(q *db.Queries) error {
		var err error
		updated, err = PerformWith(ctx, q, orderID, actor, action, note)
		return err
	})
	return updated, err
}

// PerformWith is Perform inside a transaction the caller already holds,
// so another change (such as marking a payment as paid) commits or rolls
// back together with the order's status change.
func PerformWith(ctx context.Context, q *db.Queries, orderID uuid.UUID, actor Actor, action Action, note string) (db.Order, error) {
	note = strings.TrimSpace(note)
	if NeedsNote(action) && note == "" {
		return db.Order{}, ErrNoteRequired
	}

	o, err := q.GetOrder(ctx, orderID)
	if errors.Is(err, pgx.ErrNoRows) {
		return db.Order{}, ErrNotFound
	}
	if err != nil {
		return db.Order{}, err
	}

	party := PartySystem
	if !actor.System {
		p, ok := PartyOf(o, actor.UserID)
		if !ok {
			return db.Order{}, ErrNotFound
		}
		party = p
	}

	next, err := Next(Status(o.Status), action, party)
	if err != nil {
		return db.Order{}, err
	}

	updated, err := q.TransitionOrder(ctx, db.TransitionOrderParams{
		ID:         o.ID,
		FromStatus: o.Status,
		ToStatus:   string(next),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.Order{}, ErrConflict
	}
	if err != nil {
		return db.Order{}, err
	}

	from := o.Status
	if err := q.InsertOrderEvent(ctx, db.InsertOrderEventParams{
		OrderID:    o.ID,
		ActorID:    actor.id(),
		Action:     string(action),
		FromStatus: &from,
		ToStatus:   string(next),
		Note:       note,
	}); err != nil {
		return db.Order{}, err
	}

	// Money moves in the same transaction as the status change: an order is
	// never paid without its money in escrow, or completed without paying the seller.
	var postErr error
	switch next {
	case StatusPaid:
		postErr = ledger.CapturePayment(ctx, q, updated)
	case StatusCompleted:
		postErr = ledger.ReleaseEscrow(ctx, q, updated)
	}
	if postErr != nil {
		return db.Order{}, postErr
	}
	return updated, nil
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
