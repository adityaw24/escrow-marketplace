package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"escrow-marketplace/api/internal/config"
	"escrow-marketplace/api/internal/payout"
	"escrow-marketplace/api/internal/server"
)

// fakePayouts stands in for the Xendit Payouts API.
type fakePayouts struct {
	mu      sync.Mutex
	creates int
	byID    map[string]payout.Transfer
	// next decides what the next CreatePayout call does: "", "reject" or "timeout".
	next string
}

func newFakePayouts() *fakePayouts { return &fakePayouts{byID: map[string]payout.Transfer{}} }

func (f *fakePayouts) Name() string { return "xendit" }

func (f *fakePayouts) CreatePayout(_ context.Context, req payout.Request) (payout.Transfer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	mode := f.next
	f.next = ""
	switch mode {
	case "reject":
		return payout.Transfer{}, &payout.RejectedError{Code: "INVALID_DESTINATION", Message: "invalid account"}
	case "timeout":
		return payout.Transfer{}, fmt.Errorf("%w: timeout", payout.ErrProvider)
	}
	for _, t := range f.byID {
		if t.ReferenceID == req.ReferenceID { // idempotency key reused: same payout back
			return t, nil
		}
	}
	f.creates++
	t := payout.Transfer{
		ID: fmt.Sprintf("disb-%d", f.creates), ReferenceID: req.ReferenceID, Status: "ACCEPTED", Amount: req.Amount,
	}
	f.byID[t.ID] = t
	return t, nil
}

func (f *fakePayouts) GetPayout(_ context.Context, id string) (payout.Transfer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	t, ok := f.byID[id]
	if !ok {
		return payout.Transfer{}, payout.ErrNoSuchPayout
	}
	return t, nil
}

func (f *fakePayouts) FindPayout(_ context.Context, referenceID string) (*payout.Transfer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, t := range f.byID {
		if t.ReferenceID == referenceID {
			return &t, nil
		}
	}
	return nil, nil
}

func (f *fakePayouts) set(id, status, failureCode string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	t := f.byID[id]
	t.Status, t.FailureCode = status, failureCode
	f.byID[id] = t
}

func (f *fakePayouts) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.creates
}

type ledgerFixture struct {
	t      *testing.T
	fake   *fakePayouts
	r      *gin.Engine
	seller client
	buyer  client
	admin  client
}

const feeBPS = 1000 // 10%, so the numbers are easy to check

func setupLedger(t *testing.T) *ledgerFixture {
	t.Helper()
	fresh(t)
	f := &ledgerFixture{t: t, fake: newFakePayouts()}
	// Payments are simulated (development, no payment provider); payouts go to the fake.
	f.r = server.NewRouter(config.Config{
		AppEnv:              "development",
		JWTSecret:           "integration-test-secret-at-least-32-chars",
		JWTTTL:              time.Hour,
		CORSOrigins:         []string{webOrigin},
		XenditCallbackToken: callbackToken,
		PlatformFeeBPS:      feeBPS,
		MinPayout:           10000,
	}, pool, server.WithPayoutProvider(f.fake))
	f.seller = signUp(t, "seller@test.dev", "seller")
	f.buyer = signUp(t, "buyer@test.dev", "buyer")
	signUp(t, "admin@test.dev", "buyer")
	if _, err := pool.Exec(context.Background(), `UPDATE users SET role = 'admin' WHERE email = 'admin@test.dev'`); err != nil {
		t.Fatal(err)
	}
	f.admin = f.login("admin@test.dev")
	return f
}

func (f *ledgerFixture) login(email string) client {
	f.t.Helper()
	rec := raw(f.t, f.r, "POST", "/api/v1/auth/login", `{"email":"`+email+`","password":"password123"}`, nil)
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == "access_token" {
			return client{t: f.t, cookie: ck}
		}
	}
	f.t.Fatalf("login %s: %d", email, rec.Code)
	return client{}
}

func (f *ledgerFixture) call(c client, method, path string, body any) (int, map[string]any) {
	f.t.Helper()
	var b []byte
	if body != nil {
		b, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	rec := httptest.NewRecorder()
	f.r.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

// order places an order through this fixture's router, so its fee settings apply.
func (f *ledgerFixture) order(price int) string {
	f.t.Helper()
	listingID := createListing(f.t, f.seller, price)
	code, body := f.call(f.buyer, "POST", "/api/v1/orders", map[string]any{"listing_id": listingID})
	expect(f.t, "place order", code, http.StatusCreated, body)
	return body["order"].(map[string]any)["id"].(string)
}

// completedOrder runs an order of price through to completed and returns its ID.
func (f *ledgerFixture) completedOrder(price int) string {
	f.t.Helper()
	orderID := f.order(price)
	for _, s := range []struct {
		who          client
		action, note string
	}{
		{f.buyer, "pay", ""}, {f.seller, "start", ""}, {f.seller, "deliver", "Done"}, {f.buyer, "accept", ""},
	} {
		code, body := f.call(s.who, "POST", "/api/v1/orders/"+orderID+"/actions", map[string]any{"action": s.action, "note": s.note})
		expect(f.t, s.action, code, http.StatusOK, body)
	}
	return orderID
}

func (f *ledgerFixture) wallet() map[string]float64 {
	f.t.Helper()
	code, body := f.call(f.seller, "GET", "/api/v1/wallet", nil)
	expect(f.t, "wallet", code, http.StatusOK, body)
	out := map[string]float64{}
	for k, v := range body["wallet"].(map[string]any) {
		out[k] = v.(float64)
	}
	return out
}

func (f *ledgerFixture) expectWallet(what string, available, escrow, transit, paidOut float64) {
	f.t.Helper()
	w := f.wallet()
	if w["available"] != available || w["in_escrow"] != escrow || w["in_transit"] != transit || w["paid_out"] != paidOut {
		f.t.Fatalf("%s: wallet %v, want available %v, in_escrow %v, in_transit %v, paid_out %v",
			what, w, available, escrow, transit, paidOut)
	}
}

// books returns every account's balance, and fails unless debits equal credits.
func (f *ledgerFixture) books() map[string]float64 {
	f.t.Helper()
	code, body := f.call(f.admin, "GET", "/api/v1/admin/ledger", nil)
	expect(f.t, "admin ledger", code, http.StatusOK, body)
	if body["balanced"] != true {
		f.t.Fatalf("ledger does not balance: %v", body)
	}
	out := map[string]float64{}
	for _, a := range body["accounts"].([]any) {
		a := a.(map[string]any)
		out[a["code"].(string)] = a["balance"].(float64)
	}
	return out
}

func (f *ledgerFixture) withdraw(amount int) (int, map[string]any) {
	f.t.Helper()
	return f.call(f.seller, "POST", "/api/v1/payouts", map[string]any{
		"amount": amount, "channel_code": "ID_BCA", "account_number": "1234567890", "account_holder_name": "Test Seller",
	})
}

func (f *ledgerFixture) webhook(token string, body map[string]any) (int, string) {
	f.t.Helper()
	b, _ := json.Marshal(body)
	rec := raw(f.t, f.r, "POST", "/api/webhooks/xendit/payout", string(b), map[string]string{"x-callback-token": token})
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	outcome, _ := out["outcome"].(string)
	return rec.Code, outcome
}

func TestEscrowHoldsMoneyUntilBuyerAccepts(t *testing.T) {
	f := setupLedger(t)
	orderID := f.order(500000)

	code, body := f.call(f.buyer, "GET", "/api/v1/orders/"+orderID, nil)
	expect(t, "get order", code, http.StatusOK, body)
	if fee := body["order"].(map[string]any)["platform_fee"]; fee != float64(50000) {
		t.Fatalf("platform_fee = %v, want 50000", fee)
	}

	code, body = f.call(f.buyer, "POST", "/api/v1/orders/"+orderID+"/actions", map[string]any{"action": "pay"})
	expect(t, "pay", code, http.StatusOK, body)
	f.expectWallet("after payment", 0, 450000, 0, 0)
	if b := f.books(); b["platform:cash"] != 500000 || b["platform:escrow"] != 500000 {
		t.Fatalf("after payment: %v", b)
	}

	for _, s := range []struct {
		who          client
		action, note string
	}{{f.seller, "start", ""}, {f.seller, "deliver", "Done"}, {f.buyer, "accept", ""}} {
		code, body = f.call(s.who, "POST", "/api/v1/orders/"+orderID+"/actions", map[string]any{"action": s.action, "note": s.note})
		expect(t, s.action, code, http.StatusOK, body)
	}
	f.expectWallet("after acceptance", 450000, 0, 0, 0)
	b := f.books()
	if b["platform:escrow"] != 0 || b["platform:fees"] != 50000 || b["platform:cash"] != 500000 {
		t.Fatalf("after acceptance: %v", b)
	}

	code, body = f.call(f.seller, "GET", "/api/v1/wallet/entries", nil)
	expect(t, "entries", code, http.StatusOK, body)
	items := body["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["amount"] != float64(450000) ||
		items[0].(map[string]any)["kind"] != "escrow_released" {
		t.Fatalf("entries: %v", items)
	}

	// Only sellers have a wallet; only admins see the books.
	code, body = f.call(f.buyer, "GET", "/api/v1/wallet", nil)
	expect(t, "buyer wallet", code, http.StatusForbidden, body)
	code, body = f.call(f.seller, "GET", "/api/v1/admin/ledger", nil)
	expect(t, "seller books", code, http.StatusForbidden, body)
}

func TestPayoutSucceedsThroughWebhook(t *testing.T) {
	f := setupLedger(t)
	f.completedOrder(500000) // seller gets 450000

	code, body := f.withdraw(200000)
	expect(t, "withdraw", code, http.StatusCreated, body)
	p := body["payout"].(map[string]any)
	if p["status"] != "processing" || p["account_number"] != "••••7890" {
		t.Fatalf("payout: %v", p)
	}
	f.expectWallet("in transit", 250000, 0, 200000, 0)
	if b := f.books(); b["platform:payouts_in_transit"] != 200000 {
		t.Fatalf("in transit: %v", b)
	}

	code, outcome := f.webhook("wrong", map[string]any{"id": "disb-1"})
	if code != http.StatusUnauthorized {
		t.Fatalf("bad token: %d", code)
	}

	// The webhook body only names the payout: its status comes from the provider.
	f.fake.set("disb-1", "SUCCEEDED", "")
	code, outcome = f.webhook(callbackToken, map[string]any{"event": "payout.succeeded", "data": map[string]any{"id": "disb-1", "status": "FAILED"}})
	if code != http.StatusOK || outcome != "succeeded" {
		t.Fatalf("webhook: %d %s", code, outcome)
	}
	code, outcome = f.webhook(callbackToken, map[string]any{"id": "disb-1", "status": "SUCCEEDED"})
	if code != http.StatusOK || outcome != "duplicate" {
		t.Fatalf("repeated webhook: %d %s", code, outcome)
	}
	f.expectWallet("paid out", 250000, 0, 0, 200000)
	if b := f.books(); b["platform:payouts_in_transit"] != 0 || b["platform:cash"] != 300000 {
		t.Fatalf("after payout: %v", b)
	}

	code, outcome = f.webhook(callbackToken, map[string]any{"id": "disb-unknown"})
	if code != http.StatusOK || outcome != "unknown_payout" {
		t.Fatalf("unknown payout webhook: %d %s", code, outcome)
	}
}

func TestFailedPayoutReturnsTheMoney(t *testing.T) {
	f := setupLedger(t)
	f.completedOrder(500000)

	code, body := f.withdraw(450000)
	expect(t, "withdraw", code, http.StatusCreated, body)
	f.expectWallet("in transit", 0, 0, 450000, 0)

	f.fake.set("disb-1", "FAILED", "INVALID_DESTINATION")
	if _, outcome := f.webhook(callbackToken, map[string]any{"id": "disb-1"}); outcome != "failed" {
		t.Fatalf("outcome %s", outcome)
	}
	f.expectWallet("after failure", 450000, 0, 0, 0)
	code, body = f.call(f.seller, "GET", "/api/v1/wallet", nil)
	if p := body["payouts"].([]any)[0].(map[string]any); p["status"] != "failed" || p["failure_code"] != "INVALID_DESTINATION" {
		t.Fatalf("payout: %v", p)
	}
	// A late SUCCEEDED after FAILED must not move money again.
	f.fake.set("disb-1", "SUCCEEDED", "")
	if _, outcome := f.webhook(callbackToken, map[string]any{"id": "disb-1"}); outcome != "no_change" {
		t.Fatalf("late success: %s", outcome)
	}
	f.expectWallet("after late success", 450000, 0, 0, 0)
	f.books()
}

func TestRejectedPayoutFailsAtOnce(t *testing.T) {
	f := setupLedger(t)
	f.completedOrder(500000)
	f.fake.next = "reject"
	code, body := f.withdraw(100000)
	expect(t, "withdraw", code, http.StatusCreated, body)
	if p := body["payout"].(map[string]any); p["status"] != "failed" || p["failure_code"] != "INVALID_DESTINATION" {
		t.Fatalf("payout: %v", p)
	}
	f.expectWallet("after rejection", 450000, 0, 0, 0)
	f.books()
}

func TestReversedPayoutReturnsTheMoney(t *testing.T) {
	f := setupLedger(t)
	f.completedOrder(500000)
	f.withdraw(100000)
	f.fake.set("disb-1", "SUCCEEDED", "")
	f.webhook(callbackToken, map[string]any{"id": "disb-1"})
	f.expectWallet("paid out", 350000, 0, 0, 100000)

	f.fake.set("disb-1", "REVERSED", "")
	if _, outcome := f.webhook(callbackToken, map[string]any{"id": "disb-1"}); outcome != "reversed" {
		t.Fatalf("outcome %s", outcome)
	}
	f.expectWallet("after reversal", 450000, 0, 0, 0)
	if b := f.books(); b["platform:cash"] != 500000 {
		t.Fatalf("after reversal: %v", b)
	}
}

func TestUnknownCreateOutcomeIsRetriedByReconciler(t *testing.T) {
	f := setupLedger(t)
	f.completedOrder(500000)
	f.fake.next = "timeout"
	code, body := f.withdraw(100000)
	expect(t, "withdraw", code, http.StatusCreated, body)
	if p := body["payout"].(map[string]any); p["status"] != "pending" {
		t.Fatalf("payout: %v", p)
	}
	f.expectWallet("pending", 350000, 0, 100000, 0) // reserved while the outcome is unknown

	svc := payout.NewService(pool, f.fake, 10000)
	if err := svc.Reconcile(context.Background(), 0); err != nil {
		t.Fatal(err)
	}
	if err := svc.Reconcile(context.Background(), 0); err != nil { // a second run sends nothing new
		t.Fatal(err)
	}
	if n := f.fake.count(); n != 1 {
		t.Fatalf("provider saw %d payouts, want 1", n)
	}
	code, body = f.call(f.seller, "GET", "/api/v1/wallet", nil)
	if p := body["payouts"].([]any)[0].(map[string]any); p["status"] != "processing" {
		t.Fatalf("payout after reconcile: %v", p)
	}

	f.fake.set("disb-1", "SUCCEEDED", "")
	if err := svc.Reconcile(context.Background(), 0); err != nil {
		t.Fatal(err)
	}
	f.expectWallet("after reconcile", 350000, 0, 0, 100000)
}

func TestPayoutValidation(t *testing.T) {
	f := setupLedger(t)
	f.completedOrder(500000)
	cases := []struct {
		name   string
		body   map[string]any
		status int
		code   string
	}{
		{"more than balance", map[string]any{"amount": 450001, "channel_code": "ID_BCA", "account_number": "1234567890", "account_holder_name": "A"}, 409, "insufficient_balance"},
		{"below minimum", map[string]any{"amount": 9999, "channel_code": "ID_BCA", "account_number": "1234567890", "account_holder_name": "A"}, 422, "invalid_amount"},
		{"unknown channel", map[string]any{"amount": 10000, "channel_code": "ID_NOPE", "account_number": "1234567890", "account_holder_name": "A"}, 422, "invalid_destination"},
		{"letters in account", map[string]any{"amount": 10000, "channel_code": "ID_BCA", "account_number": "12345abc", "account_holder_name": "A"}, 422, "invalid_destination"},
		{"blank holder", map[string]any{"amount": 10000, "channel_code": "ID_BCA", "account_number": "1234567890", "account_holder_name": "   "}, 422, "invalid_destination"},
		{"e-wallet maximum", map[string]any{"amount": 10000001, "channel_code": "ID_OVO", "account_number": "081234567890", "account_holder_name": "A"}, 422, "invalid_amount"},
	}
	for _, c := range cases {
		code, body := f.call(f.seller, "POST", "/api/v1/payouts", c.body)
		if code != c.status || errCode(body) != c.code {
			t.Errorf("%s: %d %v, want %d %s", c.name, code, body, c.status, c.code)
		}
	}
	code, body := f.call(f.buyer, "POST", "/api/v1/payouts", cases[0].body)
	expect(t, "buyer withdraws", code, http.StatusForbidden, body)
	if n := f.fake.count(); n != 0 {
		t.Fatalf("provider saw %d payouts, want 0", n)
	}
	f.expectWallet("unchanged", 450000, 0, 0, 0)
}

func TestConcurrentPayoutsCannotOverdraw(t *testing.T) {
	f := setupLedger(t)
	f.completedOrder(500000) // 450000 available

	var wg sync.WaitGroup
	codes := make([]int, 6)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i], _ = f.withdraw(100000)
		}()
	}
	wg.Wait()
	created, refused := 0, 0
	for _, c := range codes {
		switch c {
		case http.StatusCreated:
			created++
		case http.StatusConflict:
			refused++
		default:
			t.Fatalf("unexpected status %d", c)
		}
	}
	if created != 4 || refused != 2 {
		t.Fatalf("created %d, refused %d; want 4 and 2", created, refused)
	}
	f.expectWallet("after concurrent payouts", 50000, 0, 400000, 0)
	f.books()
}
