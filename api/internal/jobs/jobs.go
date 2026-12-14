// Package jobs runs the order deadlines in the background: unpaid orders are
// cancelled, and deliveries the buyer never answers are accepted for them, so
// sellers are not left waiting forever with their money in escrow.
package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"escrow-marketplace/api/internal/db"
	"escrow-marketplace/api/internal/order"
)

// lockKey is the Postgres advisory lock that lets only one API instance run
// the jobs at a time. Any constant works, as long as nothing else uses it.
const lockKey = 7_270_001

type Runner struct {
	pool            *pgxpool.Pool
	q               *db.Queries
	orders          *order.Service
	paymentWindow   time.Duration
	autoAcceptAfter time.Duration
}

func NewRunner(pool *pgxpool.Pool, settings order.Settings) *Runner {
	return &Runner{
		pool:            pool,
		q:               db.New(pool),
		orders:          order.NewService(pool, settings),
		paymentWindow:   settings.PaymentWindow,
		autoAcceptAfter: settings.AutoAcceptAfter,
	}
}

// Result counts what one run did.
type Result struct {
	Expired      int
	AutoAccepted int
	Skipped      bool // another instance holds the lock
}

// Run calls RunOnce every interval until ctx is cancelled.
func (r *Runner) Run(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			res, err := r.RunOnce(ctx)
			if err != nil {
				slog.Error("order jobs", "err", err)
			} else if res.Expired > 0 || res.AutoAccepted > 0 {
				slog.Info("order jobs", "expired", res.Expired, "auto_accepted", res.AutoAccepted)
			}
		}
	}
}

// RunOnce cancels overdue unpaid orders and accepts overdue deliveries.
func (r *Runner) RunOnce(ctx context.Context) (Result, error) {
	var res Result
	conn, err := r.pool.Acquire(ctx)
	if err != nil {
		return res, err
	}
	defer conn.Release()

	// A session lock on this connection: if another instance is running the
	// jobs, skip this round instead of doing the same work twice.
	var locked bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, lockKey).Scan(&locked); err != nil {
		return res, err
	}
	if !locked {
		res.Skipped = true
		return res, nil
	}
	defer func() {
		// Background context: the lock must be released even if ctx was cancelled.
		_, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, lockKey)
	}()

	now := time.Now()
	if r.paymentWindow > 0 {
		ids, err := r.q.ListUnpaidOrdersBefore(ctx, now.Add(-r.paymentWindow))
		if err != nil {
			return res, err
		}
		note := fmt.Sprintf("Not paid within %s", human(r.paymentWindow))
		res.Expired, err = r.apply(ctx, ids, order.ActionExpire, note)
		if err != nil {
			return res, err
		}
	}
	if r.autoAcceptAfter > 0 {
		cutoff := now.Add(-r.autoAcceptAfter)
		ids, err := r.q.ListDeliveredOrdersBefore(ctx, &cutoff)
		if err != nil {
			return res, err
		}
		note := fmt.Sprintf("Accepted automatically: the buyer did not respond within %s of delivery", human(r.autoAcceptAfter))
		res.AutoAccepted, err = r.apply(ctx, ids, order.ActionAutoAccept, note)
		if err != nil {
			return res, err
		}
	}
	return res, nil
}

// apply performs action on each order. An order that changed in the meantime
// (the buyer paid or answered at the last moment) is skipped, not an error.
func (r *Runner) apply(ctx context.Context, ids []uuid.UUID, action order.Action, note string) (int, error) {
	done := 0
	for _, id := range ids {
		_, err := r.orders.Perform(ctx, id, order.Actor{System: true}, action, note)
		switch {
		case err == nil:
			done++
		case errors.Is(err, order.ErrConflict), errors.Is(err, order.ErrInvalidTransition):
			// lost a race with the buyer: fine
		default:
			return done, fmt.Errorf("%s order %s: %w", action, id, err)
		}
	}
	return done, nil
}

func human(d time.Duration) string {
	if d >= 24*time.Hour && d%(24*time.Hour) == 0 {
		days := int(d / (24 * time.Hour))
		if days == 1 {
			return "1 day"
		}
		return fmt.Sprintf("%d days", days)
	}
	if d >= time.Hour && d%time.Hour == 0 {
		return fmt.Sprintf("%d hours", int(d/time.Hour))
	}
	return d.String()
}
