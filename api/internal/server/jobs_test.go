package server_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"escrow-marketplace/api/internal/jobs"
	"escrow-marketplace/api/internal/order"
)

var jobSettings = order.Settings{PaymentWindow: 25 * time.Hour, AutoAcceptAfter: 72 * time.Hour}

func backdate(t *testing.T, orderID, column string, ago time.Duration) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		`UPDATE orders SET `+column+` = now() - make_interval(secs => $2) WHERE id = $1`, orderID, ago.Seconds()); err != nil {
		t.Fatal(err)
	}
}

func orderStatus(t *testing.T, c client, orderID string) (string, []any) {
	t.Helper()
	code, body := c.do("GET", "/api/v1/orders/"+orderID, nil)
	expect(t, "get order", code, http.StatusOK, body)
	return body["order"].(map[string]any)["status"].(string), body["events"].([]any)
}

func TestJobsExpireUnpaidOrders(t *testing.T) {
	fresh(t)
	seller := signUp(t, "seller@test.dev", "seller")
	buyer := signUp(t, "buyer@test.dev", "buyer")
	listingID := createListing(t, seller, 300000)
	overdue := placeOrder(t, buyer, listingID)
	recent := placeOrder(t, buyer, listingID)
	paid := placeOrder(t, buyer, listingID)
	backdate(t, overdue, "created_at", 26*time.Hour)
	backdate(t, paid, "created_at", 26*time.Hour)
	code, body := act(buyer, paid, "pay", "")
	expect(t, "pay", code, http.StatusOK, body)

	res, err := jobs.NewRunner(pool, jobSettings).RunOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Expired != 1 || res.AutoAccepted != 0 {
		t.Fatalf("result %+v", res)
	}
	status, events := orderStatus(t, buyer, overdue)
	last := events[len(events)-1].(map[string]any)
	if status != "cancelled" || last["action"] != "expire" || last["actor_name"] != "System" || last["note"] != "Not paid within 25 hours" {
		t.Fatalf("overdue order: %s %v", status, last)
	}
	if s, _ := orderStatus(t, buyer, recent); s != "pending_payment" {
		t.Fatalf("recent order: %s", s)
	}
	if s, _ := orderStatus(t, buyer, paid); s != "paid" {
		t.Fatalf("paid order: %s", s)
	}
}

func TestJobsAutoAcceptDeliveries(t *testing.T) {
	fresh(t)
	seller := signUp(t, "seller@test.dev", "seller")
	buyer := signUp(t, "buyer@test.dev", "buyer")
	listingID := createListing(t, seller, 300000)
	orderID := placeOrder(t, buyer, listingID)
	for _, s := range []struct {
		who          client
		action, note string
	}{{buyer, "pay", ""}, {seller, "start", ""}, {seller, "deliver", "Done"}} {
		code, body := act(s.who, orderID, s.action, s.note)
		expect(t, s.action, code, http.StatusOK, body)
	}

	// Only the system may accept on the buyer's behalf.
	code, body := act(buyer, orderID, "auto_accept", "")
	expect(t, "buyer runs auto_accept", code, http.StatusForbidden, body)

	runner := jobs.NewRunner(pool, jobSettings)
	if res, err := runner.RunOnce(context.Background()); err != nil || res.AutoAccepted != 0 {
		t.Fatalf("too early: %+v %v", res, err)
	}
	backdate(t, orderID, "delivered_at", 73*time.Hour)
	if res, err := runner.RunOnce(context.Background()); err != nil || res.AutoAccepted != 1 {
		t.Fatalf("overdue: %+v %v", res, err)
	}
	if s, _ := orderStatus(t, buyer, orderID); s != "completed" {
		t.Fatalf("status %s", s)
	}
	// The seller is paid as if the buyer had accepted.
	code, body = seller.do("GET", "/api/v1/wallet", nil)
	expect(t, "wallet", code, http.StatusOK, body)
	if got := body["wallet"].(map[string]any)["available"]; got != float64(300000) {
		t.Fatalf("available = %v, want 300000", got)
	}
}

func TestJobsRunOnOneInstanceAtATime(t *testing.T) {
	fresh(t)
	ctx := context.Background()
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock(7270001)`); err != nil { // as if another instance were running
		t.Fatal(err)
	}
	res, err := jobs.NewRunner(pool, jobSettings).RunOnce(ctx)
	if err != nil || !res.Skipped {
		t.Fatalf("with the lock held elsewhere: %+v %v", res, err)
	}
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_unlock(7270001)`); err != nil {
		t.Fatal(err)
	}
	if res, err := jobs.NewRunner(pool, jobSettings).RunOnce(ctx); err != nil || res.Skipped {
		t.Fatalf("after release: %+v %v", res, err)
	}
}
