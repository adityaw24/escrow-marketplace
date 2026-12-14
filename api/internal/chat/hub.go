// Package chat lets the buyer and the seller of an order message each other
// in real time.
//
// Messages are stored in Postgres. Sending one also runs pg_notify in the same
// transaction, and every API instance LISTENs on one dedicated connection, so
// a message sent to one instance reaches browsers connected to any other.
// A notification carries only the order ID: it means "this order's chat
// changed", and each stream then reads the new messages from the database.
// Nothing is lost if a notification is missed, because streams always catch
// up from the last message they sent.
package chat

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const channel = "order_messages"

// Hub fans Postgres notifications out to the streams in this process.
type Hub struct {
	pool  *pgxpool.Pool
	mu    sync.Mutex
	subs  map[uuid.UUID]map[chan struct{}]struct{}
	ready chan struct{}
	once  sync.Once
}

func NewHub(pool *pgxpool.Pool) *Hub {
	return &Hub{pool: pool, subs: map[uuid.UUID]map[chan struct{}]struct{}{}, ready: make(chan struct{})}
}

// Subscribe returns a channel that receives a signal whenever the order's chat
// may have changed. Signals are coalesced: a slow reader gets one, not many.
func (h *Hub) Subscribe(orderID uuid.UUID) (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	h.mu.Lock()
	if h.subs[orderID] == nil {
		h.subs[orderID] = map[chan struct{}]struct{}{}
	}
	h.subs[orderID][ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.subs[orderID], ch)
		if len(h.subs[orderID]) == 0 {
			delete(h.subs, orderID)
		}
		h.mu.Unlock()
	}
}

func (h *Hub) poke(orderID uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[orderID] {
		signal(ch)
	}
}

// pokeAll wakes every stream, after a reconnect may have missed notifications.
func (h *Hub) pokeAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, chans := range h.subs {
		for ch := range chans {
			signal(ch)
		}
	}
}

func signal(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default: // already signalled
	}
}

// Ready is closed once the hub is listening for the first time.
func (h *Hub) Ready() <-chan struct{} { return h.ready }

// Run listens until ctx is cancelled, reconnecting with backoff if the
// connection drops.
func (h *Hub) Run(ctx context.Context) {
	backoff := time.Second
	for ctx.Err() == nil {
		started := time.Now()
		err := h.listen(ctx)
		if ctx.Err() != nil {
			return
		}
		if time.Since(started) > time.Minute {
			backoff = time.Second // it was healthy for a while: retry quickly
		}
		slog.Error("chat listener disconnected", "err", err, "retry_in", backoff)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

func (h *Hub) listen(ctx context.Context) error {
	// A connection of its own, outside the pool: LISTEN holds it for good,
	// and it needs a session (a transaction-mode pooler such as PgBouncer
	// cannot deliver notifications).
	conn, err := pgx.ConnectConfig(ctx, h.pool.Config().ConnConfig.Copy())
	if err != nil {
		return err
	}
	defer conn.Close(context.Background())
	if _, err := conn.Exec(ctx, "LISTEN "+channel); err != nil {
		return err
	}
	h.once.Do(func() { close(h.ready) })
	h.pokeAll()

	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		if id, err := uuid.Parse(n.Payload); err == nil {
			h.poke(id)
		}
	}
}
