package payment

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Xendit talks to the Xendit Invoice API (https://api.xendit.co).
type Xendit struct {
	secretKey string
	baseURL   string
	http      *http.Client
}

func NewXendit(secretKey, baseURL string) *Xendit {
	return &Xendit{
		secretKey: secretKey,
		baseURL:   strings.TrimRight(baseURL, "/"),
		http:      &http.Client{Timeout: 15 * time.Second},
	}
}

func (x *Xendit) Name() string { return "xendit" }

// xenditInvoice is the invoice shape in API responses and webhooks.
type xenditInvoice struct {
	ID             string   `json:"id"`
	ExternalID     string   `json:"external_id"`
	Status         string   `json:"status"`
	Amount         float64  `json:"amount"`
	PaidAmount     *float64 `json:"paid_amount"`
	PaymentMethod  string   `json:"payment_method"`
	PaymentChannel string   `json:"payment_channel"`
	PaidAt         string   `json:"paid_at"`
	InvoiceURL     string   `json:"invoice_url"`
	ExpiryDate     string   `json:"expiry_date"`
}

type xenditError struct {
	ErrorCode string `json:"error_code"`
	Message   string `json:"message"`
}

func (x *Xendit) CreateInvoice(ctx context.Context, req InvoiceRequest) (Invoice, error) {
	body := map[string]any{
		"external_id":          req.ExternalID,
		"amount":               req.Amount,
		"currency":             "IDR",
		"description":          req.Description,
		"invoice_duration":     int(req.Duration.Seconds()),
		"success_redirect_url": req.SuccessURL,
		"failure_redirect_url": req.FailureURL,
	}
	if req.PayerEmail != "" {
		body["payer_email"] = req.PayerEmail
	}
	return x.do(ctx, http.MethodPost, "/v2/invoices", body)
}

func (x *Xendit) GetInvoice(ctx context.Context, id string) (Invoice, error) {
	return x.do(ctx, http.MethodGet, "/v2/invoices/"+url.PathEscape(id), nil)
}

func (x *Xendit) do(ctx context.Context, method, path string, body any) (Invoice, error) {
	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return Invoice{}, err
		}
		reqBody = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, x.baseURL+path, reqBody)
	if err != nil {
		return Invoice{}, err
	}
	req.SetBasicAuth(x.secretKey, "") // Xendit: secret key as username, empty password
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	res, err := x.http.Do(req)
	if err != nil {
		return Invoice{}, fmt.Errorf("%w: %s %s: %v", ErrProvider, method, path, err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return Invoice{}, fmt.Errorf("%w: reading response: %v", ErrProvider, err)
	}
	if res.StatusCode >= 300 {
		var xe xenditError
		_ = json.Unmarshal(raw, &xe)
		return Invoice{}, fmt.Errorf("%w: %s %s returned %d %s: %s", ErrProvider, method, path, res.StatusCode, xe.ErrorCode, xe.Message)
	}
	return parseXenditInvoice(raw)
}

// ParseXenditCallback reads an invoice webhook body.
func ParseXenditCallback(raw []byte) (Invoice, error) {
	return parseXenditInvoice(raw)
}

func parseXenditInvoice(raw []byte) (Invoice, error) {
	var xi xenditInvoice
	if err := json.Unmarshal(raw, &xi); err != nil {
		return Invoice{}, fmt.Errorf("%w: invalid invoice JSON: %v", ErrProvider, err)
	}
	if xi.ID == "" || xi.ExternalID == "" || xi.Status == "" {
		return Invoice{}, fmt.Errorf("%w: invoice is missing id, external_id or status", ErrProvider)
	}
	amount, err := rupiah(xi.Amount)
	if err != nil {
		return Invoice{}, err
	}
	inv := Invoice{
		ID:            xi.ID,
		ExternalID:    xi.ExternalID,
		Status:        InvoiceStatus(strings.ToUpper(xi.Status)),
		Amount:        amount,
		PaymentMethod: strings.Trim(xi.PaymentMethod+" "+xi.PaymentChannel, " "),
		CheckoutURL:   xi.InvoiceURL,
		PaidAt:        parseTime(xi.PaidAt),
		ExpiresAt:     parseTime(xi.ExpiryDate),
		Raw:           json.RawMessage(raw),
	}
	if xi.PaidAmount != nil {
		if inv.PaidAmount, err = rupiah(*xi.PaidAmount); err != nil {
			return Invoice{}, err
		}
	}
	return inv, nil
}

// rupiah converts a JSON number to whole rupiah, refusing fractions.
func rupiah(v float64) (int64, error) {
	if v < 0 || v != math.Trunc(v) || v > math.MaxInt64/2 {
		return 0, fmt.Errorf("%w: invalid IDR amount %v", ErrProvider, v)
	}
	return int64(v), nil
}

func parseTime(s string) *time.Time {
	if s == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return nil
	}
	return &t
}

// ValidCallbackToken compares the x-callback-token header with the token from
// the Xendit dashboard in constant time. Hashing first also hides the length.
// Xendit does not sign invoice webhooks, so this token is the only proof that
// a webhook came from Xendit: keep it secret and rotate it if it leaks.
func ValidCallbackToken(got, want string) bool {
	if want == "" || got == "" {
		return false
	}
	g, w := sha256.Sum256([]byte(got)), sha256.Sum256([]byte(want))
	return subtle.ConstantTimeCompare(g[:], w[:]) == 1
}
