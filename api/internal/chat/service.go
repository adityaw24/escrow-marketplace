package chat

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"escrow-marketplace/api/internal/db"
	"escrow-marketplace/api/internal/order"
)

var (
	// ErrNotFound also covers orders the user is not part of.
	ErrNotFound  = errors.New("order not found")
	ErrEmpty     = errors.New("message cannot be empty")
	ErrTooLong   = errors.New("message is too long (at most 2000 characters)")
	ErrOrderShut = errors.New("this order is cancelled, so its chat is closed")
)

const maxLen = 2000

type Service struct {
	pool *pgxpool.Pool
	q    *db.Queries
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, q: db.New(pool)}
}

type Message struct {
	ID         int64     `json:"id"`
	OrderID    string    `json:"order_id"`
	SenderID   string    `json:"sender_id"`
	SenderName string    `json:"sender_name"`
	Body       string    `json:"body"`
	CreatedAt  time.Time `json:"created_at"`
}

// Authorize returns the order if userID is its buyer or seller.
func (s *Service) Authorize(ctx context.Context, orderID, userID uuid.UUID) (db.Order, error) {
	o, err := s.q.GetOrder(ctx, orderID)
	if errors.Is(err, pgx.ErrNoRows) {
		return o, ErrNotFound
	}
	if err != nil {
		return o, err
	}
	if _, ok := order.PartyOf(o, userID); !ok {
		return db.Order{}, ErrNotFound
	}
	return o, nil
}

// Send stores a message and notifies every stream of the order, on any instance.
func (s *Service) Send(ctx context.Context, orderID, userID uuid.UUID, body string) (int64, error) {
	body = strings.TrimSpace(body)
	switch {
	case body == "":
		return 0, ErrEmpty
	case len([]rune(body)) > maxLen:
		return 0, ErrTooLong
	}
	o, err := s.Authorize(ctx, orderID, userID)
	if err != nil {
		return 0, err
	}
	if order.Status(o.Status) == order.StatusCancelled {
		return 0, ErrOrderShut
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after Commit
	q := s.q.WithTx(tx)
	id, err := q.InsertOrderMessage(ctx, db.InsertOrderMessageParams{OrderID: orderID, SenderID: userID, Body: body})
	if err != nil {
		return 0, err
	}
	if err := q.NotifyOrderMessage(ctx, orderID.String()); err != nil {
		return 0, err
	}
	return id, tx.Commit(ctx)
}

// After returns up to 200 messages newer than afterID, oldest first. It does
// not check access: callers authorize first.
func (s *Service) After(ctx context.Context, orderID uuid.UUID, afterID int64) ([]Message, error) {
	rows, err := s.q.ListOrderMessagesAfter(ctx, db.ListOrderMessagesAfterParams{OrderID: orderID, AfterID: afterID})
	if err != nil {
		return nil, err
	}
	out := make([]Message, 0, len(rows))
	for _, r := range rows {
		out = append(out, Message{
			ID: r.ID, OrderID: r.OrderID.String(), SenderID: r.SenderID.String(),
			SenderName: r.SenderName, Body: r.Body, CreatedAt: r.CreatedAt,
		})
	}
	return out, nil
}
