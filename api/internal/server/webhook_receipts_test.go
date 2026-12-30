package server_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"escrow-marketplace/api/internal/db"
)

// checkReceipts sends the same delivery twice through send, as the test button
// in the Xendit dashboard does, and expects each one to move the last-received time.
func checkReceipts(t *testing.T, kind string, last func(context.Context) (time.Time, error), send func(token string) int) {
	t.Helper()
	ctx := context.Background()
	if code := send("wrong"); code != 401 {
		t.Fatalf("bad token: %d", code)
	}
	if _, err := last(ctx); err != pgx.ErrNoRows {
		t.Fatalf("a refused webhook must not count as received: %v", err)
	}
	for i := range 2 {
		if code := send(callbackToken); code != 200 {
			t.Fatalf("delivery %d: %d", i+1, code)
		}
		if at, err := last(ctx); err != nil || time.Since(at) > time.Minute {
			t.Fatalf("delivery %d: last received %v, %v", i+1, at, err)
		}
		// Age the receipt, so the next delivery has to renew it.
		if _, err := pool.Exec(ctx, `UPDATE webhook_receipts SET received_at = '2020-01-01' WHERE kind = $1`, kind); err != nil {
			t.Fatal(err)
		}
	}
}

func TestInvoiceTestDeliveriesCountAsReceived(t *testing.T) {
	f := setupPayment(t)
	cb := paidCallback("invoice_123124123", "579c8d61f23fa4ca35e52da4", 50000)
	checkReceipts(t, "invoice", db.New(pool).AdminLastInvoiceWebhook, func(token string) int {
		code, _ := f.webhook(token, cb)
		return code
	})
}

func TestPayoutTestDeliveriesCountAsReceived(t *testing.T) {
	f := setupLedger(t)
	checkReceipts(t, "payout", db.New(pool).AdminLastPayoutWebhook, func(token string) int {
		code, _ := f.webhook(token, map[string]any{"id": "disb-test"})
		return code
	})
}
