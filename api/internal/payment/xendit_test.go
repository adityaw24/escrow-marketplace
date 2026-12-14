package payment

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestXenditCreateInvoiceRequest(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "xnd_development_secret" || pass != "" {
			t.Errorf("want basic auth with the secret key and no password, got %q %q %v", user, pass, ok)
		}
		if r.Method != http.MethodPost || r.URL.Path != "/v2/invoices" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"id":"inv_123","external_id":"pay_1","status":"PENDING","amount":750000,
			"invoice_url":"https://checkout-staging.xendit.co/web/inv_123","expiry_date":"2026-12-15T05:00:00.000Z"}`))
	}))
	defer srv.Close()

	inv, err := NewXendit("xnd_development_secret", srv.URL).CreateInvoice(context.Background(), InvoiceRequest{
		ExternalID: "pay_1", Amount: 750000, PayerEmail: "buyer@test.dev", Description: "Logo design",
		Duration: 24 * time.Hour, SuccessURL: "http://web/orders/1", FailureURL: "http://web/orders/1",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"external_id": "pay_1", "amount": float64(750000), "currency": "IDR", "payer_email": "buyer@test.dev",
		"description": "Logo design", "invoice_duration": float64(86400),
		"success_redirect_url": "http://web/orders/1", "failure_redirect_url": "http://web/orders/1",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("request %s: got %v, want %v", k, got[k], v)
		}
	}
	if inv.ID != "inv_123" || inv.Status != InvoicePending || inv.Amount != 750000 ||
		inv.CheckoutURL != "https://checkout-staging.xendit.co/web/inv_123" || inv.ExpiresAt == nil {
		t.Errorf("unexpected invoice %+v", inv)
	}
}

func TestXenditErrorsAreWrapped(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() != "/v2/invoices/a%2Fb" {
			t.Errorf("invoice ID must be escaped in the path, got %s", r.URL.EscapedPath())
		}
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error_code":"INVALID_API_KEY","message":"API key is invalid"}`))
	}))
	defer srv.Close()

	_, err := NewXendit("bad", srv.URL).GetInvoice(context.Background(), "a/b")
	if !errors.Is(err, ErrProvider) || !strings.Contains(err.Error(), "INVALID_API_KEY") {
		t.Fatalf("want wrapped provider error with Xendit's code, got %v", err)
	}
}

func TestParseXenditCallback(t *testing.T) {
	inv, err := ParseXenditCallback([]byte(`{"id":"inv_1","external_id":"pay_1","status":"PAID","amount":750000,
		"paid_amount":750000,"payment_method":"QR_CODE","payment_channel":"QRIS","paid_at":"2026-12-14T05:00:00.123Z"}`))
	if err != nil {
		t.Fatal(err)
	}
	if inv.Status != InvoicePaid || inv.PaidAmount != 750000 || inv.PaymentMethod != "QR_CODE QRIS" || inv.PaidAt == nil {
		t.Errorf("unexpected %+v", inv)
	}

	for name, body := range map[string]string{
		"fractional rupiah": `{"id":"i","external_id":"e","status":"PAID","amount":100.5}`,
		"missing id":        `{"external_id":"e","status":"PAID","amount":100}`,
		"not json":          `status=PAID`,
	} {
		if _, err := ParseXenditCallback([]byte(body)); !errors.Is(err, ErrProvider) {
			t.Errorf("%s: want error, got %v", name, err)
		}
	}
}

func TestValidCallbackToken(t *testing.T) {
	cases := []struct {
		got, want string
		ok        bool
	}{
		{"secret-token", "secret-token", true},
		{"secret-tokeN", "secret-token", false},
		{"secret", "secret-token", false},
		{"", "secret-token", false},
		{"", "", false}, // an unset token must never accept anything
	}
	for _, c := range cases {
		if ValidCallbackToken(c.got, c.want) != c.ok {
			t.Errorf("ValidCallbackToken(%q, %q) != %v", c.got, c.want, c.ok)
		}
	}
}
