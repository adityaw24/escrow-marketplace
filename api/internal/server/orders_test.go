package server_test

import (
	"net/http"
	"sync"
	"testing"
)

func createListing(t *testing.T, seller client, price int) string {
	t.Helper()
	code, body := seller.do("POST", "/api/v1/listings", map[string]any{
		"title":         "Landing page in Next.js",
		"description":   "A responsive landing page built with Next.js and Tailwind CSS.",
		"category":      "development",
		"price":         price,
		"delivery_days": 7,
	})
	expect(t, "create listing", code, http.StatusCreated, body)
	return body["listing"].(map[string]any)["id"].(string)
}

func placeOrder(t *testing.T, buyer client, listingID string) string {
	t.Helper()
	code, body := buyer.do("POST", "/api/v1/orders", map[string]any{"listing_id": listingID, "requirements": "Brand colors: green"})
	expect(t, "place order", code, http.StatusCreated, body)
	return body["order"].(map[string]any)["id"].(string)
}

func act(c client, orderID, action, note string) (int, map[string]any) {
	return c.do("POST", "/api/v1/orders/"+orderID+"/actions", map[string]any{"action": action, "note": note})
}

func errCode(body map[string]any) string {
	if e, ok := body["error"].(map[string]any); ok {
		return e["code"].(string)
	}
	return ""
}

func TestOrderLifecycle(t *testing.T) {
	fresh(t)
	seller := signUp(t, "seller@test.dev", "seller")
	buyer := signUp(t, "buyer@test.dev", "buyer")
	outsider := signUp(t, "outsider@test.dev", "buyer")
	listingID := createListing(t, seller, 500000)

	code, body := seller.do("POST", "/api/v1/orders", map[string]any{"listing_id": listingID})
	expect(t, "seller places order", code, http.StatusForbidden, body)

	orderID := placeOrder(t, buyer, listingID)

	// Changing the listing later must not change what the buyer agreed to.
	code, body = seller.do("PATCH", "/api/v1/listings/"+listingID, map[string]any{"price": 900000})
	expect(t, "seller raises price", code, http.StatusOK, body)
	code, body = buyer.do("GET", "/api/v1/orders/"+orderID, nil)
	expect(t, "buyer gets order", code, http.StatusOK, body)
	if o := body["order"].(map[string]any); o["amount"] != float64(500000) || o["status"] != "pending_payment" {
		t.Fatalf("unexpected order: %v", o)
	}

	code, body = outsider.do("GET", "/api/v1/orders/"+orderID, nil)
	expect(t, "outsider gets order", code, http.StatusNotFound, body)
	code, body = act(outsider, orderID, "cancel", "")
	expect(t, "outsider cancels", code, http.StatusNotFound, body)

	steps := []struct {
		who        client
		name       string
		action     string
		note       string
		wantStatus int
		wantCode   string
		wantState  string
	}{
		{seller, "seller starts before payment", "start", "", 409, "invalid_transition", ""},
		{buyer, "buyer accepts before delivery", "accept", "", 409, "invalid_transition", ""},
		{seller, "seller simulates payment", "pay", "", 403, "action_not_allowed", ""},
		{buyer, "unknown action", "refund_everything", "", 400, "unknown_action", ""},
		{buyer, "buyer pays (simulated)", "pay", "", 200, "", "paid"},
		{buyer, "buyer pays twice", "pay", "", 409, "invalid_transition", ""},
		{buyer, "buyer starts work", "start", "", 403, "action_not_allowed", ""},
		{seller, "seller starts", "start", "", 200, "", "in_progress"},
		{seller, "seller delivers without note", "deliver", "  ", 400, "note_required", ""},
		{seller, "seller delivers", "deliver", "Figma and code attached", 200, "", "delivered"},
		{buyer, "buyer asks for revision", "request_revision", "Bigger logo please", 200, "", "in_progress"},
		{seller, "seller delivers again", "deliver", "Logo enlarged", 200, "", "delivered"},
		{seller, "seller accepts own work", "accept", "", 403, "action_not_allowed", ""},
		{buyer, "buyer accepts", "accept", "", 200, "", "completed"},
		{buyer, "buyer cancels completed order", "cancel", "", 409, "invalid_transition", ""},
	}
	for _, s := range steps {
		code, body := act(s.who, orderID, s.action, s.note)
		expect(t, s.name, code, s.wantStatus, body)
		if s.wantCode != "" && errCode(body) != s.wantCode {
			t.Fatalf("%s: error code %q, want %q", s.name, errCode(body), s.wantCode)
		}
		if s.wantState != "" && body["order"].(map[string]any)["status"] != s.wantState {
			t.Fatalf("%s: status %v, want %s", s.name, body["order"].(map[string]any)["status"], s.wantState)
		}
	}

	code, body = buyer.do("GET", "/api/v1/orders/"+orderID, nil)
	expect(t, "final order", code, http.StatusOK, body)
	if n := len(body["available_actions"].([]any)); n != 0 {
		t.Errorf("completed order should have no actions, got %v", body["available_actions"])
	}
	events := body["events"].([]any)
	wantActions := []string{"create", "pay", "start", "deliver", "request_revision", "deliver", "accept"}
	if len(events) != len(wantActions) {
		t.Fatalf("got %d events, want %d: %v", len(events), len(wantActions), events)
	}
	for i, a := range wantActions {
		if events[i].(map[string]any)["action"] != a {
			t.Errorf("event %d: action %v, want %s", i, events[i].(map[string]any)["action"], a)
		}
	}
	if events[1].(map[string]any)["actor_name"] != "System" {
		t.Errorf("payment should be recorded as a system action, got %v", events[1])
	}

	for _, c := range []struct {
		who  client
		role string
	}{{buyer, "buyer"}, {seller, "seller"}} {
		code, body = c.who.do("GET", "/api/v1/me/orders", nil)
		expect(t, c.role+" lists orders", code, http.StatusOK, body)
		items := body["items"].([]any)
		if len(items) != 1 || items[0].(map[string]any)["my_role"] != c.role {
			t.Errorf("%s: unexpected orders %v", c.role, items)
		}
	}
	code, body = outsider.do("GET", "/api/v1/me/orders", nil)
	expect(t, "outsider lists orders", code, http.StatusOK, body)
	if n := len(body["items"].([]any)); n != 0 {
		t.Errorf("outsider should see no orders, got %d", n)
	}
}

func TestOrderCreationRules(t *testing.T) {
	fresh(t)
	seller := signUp(t, "seller@test.dev", "seller")
	buyer := signUp(t, "buyer@test.dev", "buyer")
	listingID := createListing(t, seller, 250000)

	code, body := buyer.do("POST", "/api/v1/orders", map[string]any{"listing_id": "not-a-uuid"})
	expect(t, "malformed listing id", code, http.StatusBadRequest, body)

	code, body = buyer.do("POST", "/api/v1/orders", map[string]any{"listing_id": "00000000-0000-0000-0000-000000000000"})
	expect(t, "unknown listing", code, http.StatusUnprocessableEntity, body)

	code, body = seller.do("PATCH", "/api/v1/listings/"+listingID, map[string]any{"status": "paused"})
	expect(t, "pause listing", code, http.StatusOK, body)
	code, body = buyer.do("POST", "/api/v1/orders", map[string]any{"listing_id": listingID})
	expect(t, "order paused listing", code, http.StatusUnprocessableEntity, body)

	code, body = seller.do("PATCH", "/api/v1/listings/"+listingID, map[string]any{"status": "active"})
	expect(t, "reactivate listing", code, http.StatusOK, body)
	orderID := placeOrder(t, buyer, listingID)

	code, body = act(buyer, orderID, "cancel", "")
	expect(t, "buyer cancels", code, http.StatusOK, body)
	if body["order"].(map[string]any)["cancelled_at"] == nil {
		t.Error("cancelled_at should be set")
	}
	code, body = act(buyer, orderID, "pay", "")
	expect(t, "pay cancelled order", code, http.StatusConflict, body)
}

// Many requests race to change the same order. The compare-and-set update
// must let exactly one win; the rest get 409 instead of overwriting it.
func TestConcurrentActionsOnlyOneWins(t *testing.T) {
	fresh(t)
	seller := signUp(t, "seller@test.dev", "seller")
	buyer := signUp(t, "buyer@test.dev", "buyer")
	orderID := placeOrder(t, buyer, createListing(t, seller, 100000))

	const n = 10
	codes := make([]int, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			action := "cancel"
			if i%2 == 0 {
				action = "pay"
			}
			codes[i], _ = act(buyer, orderID, action, "")
		}()
	}
	wg.Wait()

	ok, conflict := 0, 0
	for _, c := range codes {
		switch c {
		case http.StatusOK:
			ok++
		case http.StatusConflict:
			conflict++
		}
	}
	if ok != 1 || conflict != n-1 {
		t.Fatalf("want 1 success and %d conflicts, got %d and %d (codes %v)", n-1, ok, conflict, codes)
	}

	_, body := buyer.do("GET", "/api/v1/orders/"+orderID, nil)
	if n := len(body["events"].([]any)); n != 2 {
		t.Fatalf("want exactly 2 events (create + one winner), got %d", n)
	}
}
