package payout

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestXenditCreatePayoutRequest(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, _ := r.BasicAuth()
		if r.Method != http.MethodPost || r.URL.Path != "/v2/payouts" || user != "xnd_test" || pass != "" {
			t.Errorf("unexpected request %s %s (auth %q:%q)", r.Method, r.URL.Path, user, pass)
		}
		if k := r.Header.Get("Idempotency-key"); k != "ref-1" {
			t.Errorf("Idempotency-key = %q, want ref-1", k)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &got)
		_, _ = w.Write([]byte(`{"id":"disb-1","amount":150000,"channel_code":"ID_BCA","currency":"IDR",
			"reference_id":"ref-1","status":"ACCEPTED","estimated_arrival_time":"2026-12-14T06:47:36.274Z"}`))
	}))
	defer srv.Close()

	x := NewXendit("xnd_test", srv.URL)
	tr, err := x.CreatePayout(context.Background(), Request{
		ReferenceID: "ref-1", ChannelCode: "ID_BCA", AccountNumber: "1234567890",
		AccountHolderName: "Budi", Amount: 150000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if tr.ID != "disb-1" || tr.ReferenceID != "ref-1" || tr.Status != "ACCEPTED" || tr.Amount != 150000 || tr.EstimatedArrival == nil {
		t.Fatalf("transfer = %+v", tr)
	}
	props, _ := got["channel_properties"].(map[string]any)
	if got["reference_id"] != "ref-1" || got["channel_code"] != "ID_BCA" || got["amount"] != float64(150000) ||
		got["currency"] != "IDR" || props["account_number"] != "1234567890" || props["account_holder_name"] != "Budi" {
		t.Fatalf("request body = %v", got)
	}
}

func TestXenditErrorMapping(t *testing.T) {
	cases := []struct {
		name   string
		method string
		status int
		body   string
		want   error
	}{
		{"validation error", "POST", 400, `{"error_code":"API_VALIDATION_ERROR","message":"bad"}`, ErrRejected},
		{"no permission", "POST", 403, `{"error_code":"REQUEST_FORBIDDEN_ERROR"}`, ErrRejected},
		{"duplicate key", "POST", 409, `{"error_code":"DUPLICATE_ERROR"}`, ErrDuplicate},
		{"rate limited", "POST", 429, `{}`, ErrProvider},
		{"server error", "POST", 500, `{}`, ErrProvider},
		{"lookup not found", "GET", 404, `{"error_code":"DATA_NOT_FOUND"}`, ErrNoSuchPayout},
		{"lookup bad request", "GET", 400, `{}`, ErrProvider},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(c.status)
				_, _ = w.Write([]byte(c.body))
			}))
			defer srv.Close()
			x := NewXendit("k", srv.URL)
			var err error
			if c.method == "POST" {
				_, err = x.CreatePayout(context.Background(), Request{ReferenceID: "r", Amount: 1})
			} else {
				_, err = x.GetPayout(context.Background(), "disb-1")
			}
			if !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
			var rej *RejectedError
			if c.want == ErrRejected && (!errors.As(err, &rej) || rej.Code == "") {
				t.Fatalf("rejection has no code: %v", err)
			}
		})
	}
}

func TestXenditFindPayout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("reference_id") == "known" {
			_, _ = w.Write([]byte(`{"has_more":false,"data":[{"id":"disb-9","reference_id":"known","status":"SUCCEEDED","amount":10000}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"has_more":false,"data":[]}`))
	}))
	defer srv.Close()
	x := NewXendit("k", srv.URL)

	tr, err := x.FindPayout(context.Background(), "known")
	if err != nil || tr == nil || tr.ID != "disb-9" || tr.Status != "SUCCEEDED" {
		t.Fatalf("known: %+v %v", tr, err)
	}
	tr, err = x.FindPayout(context.Background(), "missing")
	if err != nil || tr != nil {
		t.Fatalf("missing: %+v %v", tr, err)
	}
}

func TestParsePayoutRejectsBadAmounts(t *testing.T) {
	for _, body := range []string{
		`{"id":"d","status":"SUCCEEDED","amount":100.5}`,
		`{"id":"d","status":"SUCCEEDED","amount":-1}`,
		`{"id":"d","status":"SUCCEEDED","amount":100,"currency":"PHP"}`,
		`{"status":"SUCCEEDED","amount":100}`,
	} {
		if _, err := parseXenditPayout([]byte(body)); err == nil {
			t.Errorf("accepted %s", body)
		}
	}
}

func TestWebhookPayoutID(t *testing.T) {
	for body, want := range map[string]string{
		`{"id":"disb-1","status":"SUCCEEDED"}`:                "disb-1",
		`{"event":"payout.succeeded","data":{"id":"disb-2"}}`: "disb-2",
		`{"id":"outer","data":{"id":"inner"}}`:                "inner",
	} {
		got, err := WebhookPayoutID([]byte(body))
		if err != nil || got != want {
			t.Errorf("%s: got %q %v, want %q", body, got, err, want)
		}
	}
	for _, body := range []string{`{}`, `not json`, `{"data":{}}`} {
		if _, err := WebhookPayoutID([]byte(body)); err == nil {
			t.Errorf("accepted %s", body)
		}
	}
}

func TestLocalStatus(t *testing.T) {
	for in, want := range map[string]string{
		"ACCEPTED": StatusProcessing, "REQUESTED": StatusProcessing, "SUCCEEDED": StatusSucceeded,
		"FAILED": StatusFailed, "CANCELLED": StatusFailed, "REVERSED": StatusReversed,
	} {
		if got, ok := localStatus(in); !ok || got != want {
			t.Errorf("%s: got %s %v, want %s", in, got, ok, want)
		}
	}
	if _, ok := localStatus("LOCKED"); ok {
		t.Error("unknown status should be ignored")
	}
}
