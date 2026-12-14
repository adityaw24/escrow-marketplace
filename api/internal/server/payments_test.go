package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"escrow-marketplace/api/internal/config"
	"escrow-marketplace/api/internal/payment"
	"escrow-marketplace/api/internal/server"
)

const callbackToken = "test-callback-token"

// fakeXendit stands in for the Xendit API.
type fakeXendit struct {
	mu       sync.Mutex
	creates  int
	gets     int
	lastReq  payment.InvoiceRequest
	invoices map[string]payment.Invoice
}

func newFakeXendit() *fakeXendit { return &fakeXendit{invoices: map[string]payment.Invoice{}} }

func (f *fakeXendit) Name() string { return "xendit" }

func (f *fakeXendit) CreateInvoice(_ context.Context, req payment.InvoiceRequest) (payment.Invoice, error) {
	time.Sleep(20 * time.Millisecond) // like a real network call, so concurrent clicks overlap
	f.mu.Lock()
	defer f.mu.Unlock()
	f.creates++
	f.lastReq = req
	exp := time.Now().Add(req.Duration)
	inv := payment.Invoice{
		ID: fmt.Sprintf("inv_%d", f.creates), ExternalID: req.ExternalID, Status: payment.InvoicePending,
		Amount: req.Amount, CheckoutURL: fmt.Sprintf("https://checkout.test/inv_%d", f.creates), ExpiresAt: &exp,
	}
	f.invoices[inv.ID] = inv
	return inv, nil
}

func (f *fakeXendit) GetInvoice(_ context.Context, id string) (payment.Invoice, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gets++
	inv := f.invoices[id]
	inv.Raw, _ = json.Marshal(map[string]any{"id": inv.ID, "status": inv.Status})
	return inv, nil
}

func (f *fakeXendit) setStatus(id string, s payment.InvoiceStatus) {
	f.mu.Lock()
	defer f.mu.Unlock()
	inv := f.invoices[id]
	inv.Status = s
	f.invoices[id] = inv
}

func (f *fakeXendit) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.creates
}

func paymentsRouter(fake *fakeXendit) *gin.Engine {
	return server.NewRouter(config.Config{
		AppEnv:              "development",
		JWTSecret:           "integration-test-secret-at-least-32-chars",
		JWTTTL:              time.Hour,
		CORSOrigins:         []string{webOrigin},
		XenditCallbackToken: callbackToken,
		WebURL:              "http://web.test",
		InvoiceDuration:     24 * time.Hour,
	}, pool, server.WithPaymentProvider(fake))
}

type paymentFixture struct {
	t        *testing.T
	fake     *fakeXendit
	r        *gin.Engine
	buyer    client
	seller   client
	orderID  string
	listings string
}

func setupPayment(t *testing.T) *paymentFixture {
	t.Helper()
	fresh(t)
	f := &paymentFixture{t: t, fake: newFakeXendit()}
	f.r = paymentsRouter(f.fake)
	// signUp and the order helpers use the package router; data lives in the same database.
	f.seller = signUp(t, "seller@test.dev", "seller")
	f.buyer = signUp(t, "buyer@test.dev", "buyer")
	f.listings = createListing(t, f.seller, 750000)
	f.orderID = placeOrder(t, f.buyer, f.listings)
	return f
}

func (f *paymentFixture) as(c client, method, path string) (int, map[string]any) {
	f.t.Helper()
	rec := raw(f.t, f.r, method, path, "", map[string]string{"Cookie": c.cookie.String()})
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return rec.Code, body
}

func (f *paymentFixture) checkout() map[string]any {
	f.t.Helper()
	code, body := f.as(f.buyer, "POST", "/api/v1/orders/"+f.orderID+"/payment")
	expect(f.t, "checkout", code, http.StatusOK, body)
	return body["payment"].(map[string]any)
}

func (f *paymentFixture) webhook(token string, fields map[string]any) (int, string) {
	f.t.Helper()
	b, _ := json.Marshal(fields)
	rec := raw(f.t, f.r, "POST", "/api/webhooks/xendit/invoice", string(b), map[string]string{"x-callback-token": token})
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	outcome, _ := body["outcome"].(string)
	return rec.Code, outcome
}

func paidCallback(paymentID, invoiceID string, amount int) map[string]any {
	return map[string]any{
		"id": invoiceID, "external_id": paymentID, "status": "PAID", "amount": amount, "paid_amount": amount,
		"payment_method": "QR_CODE", "payment_channel": "QRIS", "paid_at": "2026-12-14T05:00:00.000Z",
	}
}

func (f *paymentFixture) order() map[string]any {
	f.t.Helper()
	code, body := f.as(f.buyer, "GET", "/api/v1/orders/"+f.orderID)
	expect(f.t, "get order", code, http.StatusOK, body)
	return body
}

func TestCheckoutAndPaidWebhook(t *testing.T) {
	f := setupPayment(t)

	if code, body := f.as(f.seller, "POST", "/api/v1/orders/"+f.orderID+"/payment"); code != http.StatusForbidden {
		t.Fatalf("seller checkout: %d %v", code, body)
	}
	outsider := signUp(t, "outsider@test.dev", "buyer")
	if code, _ := f.as(outsider, "POST", "/api/v1/orders/"+f.orderID+"/payment"); code != http.StatusNotFound {
		t.Fatalf("outsider checkout: %d", code)
	}

	p := f.checkout()
	if p["checkout_url"] != "https://checkout.test/inv_1" || p["amount"] != float64(750000) || p["status"] != "pending" {
		t.Fatalf("unexpected payment %v", p)
	}
	if again := f.checkout(); again["id"] != p["id"] || f.fake.count() != 1 {
		t.Fatalf("a second click must reuse the open invoice: %v, %d invoices created", again, f.fake.count())
	}

	// With a real provider the simulated payment is gone.
	o := f.order()
	for _, a := range o["available_actions"].([]any) {
		if a == "pay" {
			t.Fatal("simulated pay must not be offered when Xendit is configured")
		}
	}
	if code, _ := f.as(f.buyer, "GET", "/api/v1/orders/"+f.orderID+"/payment"); code != 200 {
		t.Fatalf("get payment: %d", code)
	}

	pid := p["id"].(string)
	if code, _ := f.webhook("wrong-token", paidCallback(pid, "inv_1", 750000)); code != http.StatusUnauthorized {
		t.Fatalf("webhook with a wrong token: %d", code)
	}
	if code, _ := f.webhook("", paidCallback(pid, "inv_1", 750000)); code != http.StatusUnauthorized {
		t.Fatalf("webhook without a token: %d", code)
	}
	if f.order()["order"].(map[string]any)["status"] != "pending_payment" {
		t.Fatal("rejected webhooks must not change the order")
	}

	if code, outcome := f.webhook(callbackToken, paidCallback(pid, "inv_1", 750000)); code != 200 || outcome != "paid" {
		t.Fatalf("paid webhook: %d %q", code, outcome)
	}
	o = f.order()
	if o["order"].(map[string]any)["status"] != "paid" {
		t.Fatalf("order should be paid: %v", o["order"])
	}
	events := o["events"].([]any)
	last := events[len(events)-1].(map[string]any)
	if last["action"] != "pay" || last["actor_name"] != "System" || last["note"] != "Paid via xendit (QR_CODE QRIS)" {
		t.Errorf("unexpected payment event %v", last)
	}

	// Xendit retries and sends SETTLED later: neither may pay twice.
	if code, outcome := f.webhook(callbackToken, paidCallback(pid, "inv_1", 750000)); code != 200 || outcome != "duplicate" {
		t.Errorf("repeated webhook: %d %q", code, outcome)
	}
	settled := paidCallback(pid, "inv_1", 750000)
	settled["status"] = "SETTLED"
	if code, outcome := f.webhook(callbackToken, settled); code != 200 || outcome != "no_change" {
		t.Errorf("settled webhook: %d %q", code, outcome)
	}
	if n := len(f.order()["events"].([]any)); n != len(events) {
		t.Errorf("order history grew from %d to %d events", len(events), n)
	}

	_, body := f.as(f.buyer, "GET", "/api/v1/orders/"+f.orderID+"/payment")
	pay := body["payment"].(map[string]any)
	if pay["status"] != "paid" || pay["checkout_url"] != nil || pay["payment_method"] != "QR_CODE QRIS" {
		t.Errorf("payment after webhook: %v", pay)
	}
	if code, _ := f.as(f.buyer, "POST", "/api/v1/orders/"+f.orderID+"/payment"); code != http.StatusConflict {
		t.Errorf("checkout on a paid order: %d", code)
	}
}

func TestWebhookWithWrongAmountDoesNotPay(t *testing.T) {
	f := setupPayment(t)
	pid := f.checkout()["id"].(string)

	if code, outcome := f.webhook(callbackToken, paidCallback(pid, "inv_1", 1000)); code != 200 || outcome != "amount_mismatch" {
		t.Fatalf("underpaid webhook: %d %q", code, outcome)
	}
	if f.order()["order"].(map[string]any)["status"] != "pending_payment" {
		t.Fatal("an underpaid order must not be marked as paid")
	}
}

func TestExpiredInvoiceThenNewOne(t *testing.T) {
	f := setupPayment(t)
	first := f.checkout()["id"].(string)

	expired := paidCallback(first, "inv_1", 750000)
	expired["status"] = "EXPIRED"
	if code, outcome := f.webhook(callbackToken, expired); code != 200 || outcome != "expired" {
		t.Fatalf("expired webhook: %d %q", code, outcome)
	}
	second := f.checkout()
	if second["id"] == first || second["checkout_url"] != "https://checkout.test/inv_2" {
		t.Fatalf("expected a fresh invoice, got %v", second)
	}
}

func TestPaymentAfterCancelNeedsRefund(t *testing.T) {
	f := setupPayment(t)
	pid := f.checkout()["id"].(string)
	code, body := act(f.buyer, f.orderID, "cancel", "")
	expect(t, "cancel", code, http.StatusOK, body)

	if code, outcome := f.webhook(callbackToken, paidCallback(pid, "inv_1", 750000)); code != 200 || outcome != "refund_required" {
		t.Fatalf("late payment: %d %q", code, outcome)
	}
	if f.order()["order"].(map[string]any)["status"] != "cancelled" {
		t.Fatal("a cancelled order must stay cancelled")
	}
	_, body = f.as(f.buyer, "GET", "/api/v1/orders/"+f.orderID+"/payment")
	if body["payment"].(map[string]any)["status"] != "refund_required" {
		t.Errorf("payment should be flagged for refund: %v", body["payment"])
	}
}

func TestWebhookForUnknownPayment(t *testing.T) {
	f := setupPayment(t)
	cb := paidCallback("00000000-0000-0000-0000-000000000000", "inv_x", 750000)
	if code, outcome := f.webhook(callbackToken, cb); code != 200 || outcome != "unknown_payment" {
		t.Fatalf("unknown payment: %d %q (must be 200 so Xendit stops retrying)", code, outcome)
	}
}

func TestReconcileCatchesMissedWebhook(t *testing.T) {
	f := setupPayment(t)
	f.checkout()
	f.fake.setStatus("inv_1", payment.InvoicePaid)

	svc := payment.NewService(pool, f.fake, "http://web.test", 24*time.Hour)
	if err := svc.Reconcile(context.Background(), -time.Minute); err != nil {
		t.Fatal(err)
	}
	if f.order()["order"].(map[string]any)["status"] != "paid" {
		t.Fatal("reconciliation should have marked the order as paid")
	}
}

func TestReturnPageRefreshConfirmsPayment(t *testing.T) {
	f := setupPayment(t)
	paymentID := f.checkout()["id"].(string)

	f.fake.mu.Lock()
	req := f.fake.lastReq
	f.fake.mu.Unlock()
	want := "http://web.test/orders/" + f.orderID + "/payment/return"
	if req.SuccessURL != want+"?result=success" || req.FailureURL != want+"?result=failed" {
		t.Fatalf("redirect URLs = %q, %q; want the return page", req.SuccessURL, req.FailureURL)
	}

	refresh := func(c client) (int, map[string]any) {
		return f.as(c, "POST", "/api/v1/orders/"+f.orderID+"/payment/refresh")
	}
	gets := func() int {
		f.fake.mu.Lock()
		defer f.fake.mu.Unlock()
		return f.fake.gets
	}

	// Not paid yet: still pending, and the provider was asked.
	code, body := refresh(f.buyer)
	expect(t, "refresh", code, http.StatusOK, body)
	if s := body["payment"].(map[string]any)["status"]; s != "pending" {
		t.Fatalf("status = %v, want pending", s)
	}
	if gets() != 1 {
		t.Fatalf("provider checks = %d, want 1", gets())
	}

	// The buyer pays, but no webhook arrives. Within RefreshGap the stored
	// status is returned without asking the provider again.
	f.fake.setStatus("inv_1", payment.InvoicePaid)
	_, body = refresh(f.seller)
	if s := body["payment"].(map[string]any)["status"]; s != "pending" || gets() != 1 {
		t.Fatalf("status = %v after %d checks; want pending from the database, 1 check", s, gets())
	}

	time.Sleep(payment.RefreshGap)
	code, body = refresh(f.buyer)
	expect(t, "refresh after gap", code, http.StatusOK, body)
	p := body["payment"].(map[string]any)
	if p["status"] != "paid" || p["id"] != paymentID {
		t.Fatalf("payment = %v, want %s paid", p, paymentID)
	}
	if f.order()["order"].(map[string]any)["status"] != "paid" {
		t.Fatal("refresh should have marked the order as paid")
	}

	// Settled payments are never checked again.
	refresh(f.buyer)
	if gets() != 2 {
		t.Fatalf("provider checks = %d, want 2", gets())
	}

	// Only the buyer and seller can see it.
	stranger := signUp(t, "stranger@test.dev", "buyer")
	if code, _ := refresh(stranger); code != http.StatusNotFound {
		t.Fatalf("stranger refresh = %d, want 404", code)
	}
}

func TestConcurrentCheckoutCreatesOneInvoice(t *testing.T) {
	f := setupPayment(t)
	var wg sync.WaitGroup
	codes := make([]int, 8)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i], _ = f.as(f.buyer, "POST", "/api/v1/orders/"+f.orderID+"/payment")
		}()
	}
	wg.Wait()
	for _, c := range codes {
		if c != http.StatusOK && c != http.StatusConflict {
			t.Fatalf("unexpected status in %v", codes)
		}
	}
	if n := f.fake.count(); n != 1 {
		t.Fatalf("want exactly 1 invoice for concurrent clicks, got %d (codes %v)", n, codes)
	}
}

func TestConcurrentDuplicateWebhooksPayOnce(t *testing.T) {
	f := setupPayment(t)
	pid := f.checkout()["id"].(string)

	var wg sync.WaitGroup
	outcomes := make([]string, 6)
	for i := range outcomes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, outcomes[i] = f.webhook(callbackToken, paidCallback(pid, "inv_1", 750000))
		}()
	}
	wg.Wait()
	paid := 0
	for _, o := range outcomes {
		if o == "paid" {
			paid++
		} else if o != "duplicate" {
			t.Fatalf("unexpected outcome in %v", outcomes)
		}
	}
	if paid != 1 {
		t.Fatalf("want exactly one paid outcome, got %v", outcomes)
	}
}
