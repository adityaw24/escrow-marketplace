// Package payment takes payments for orders through a payment provider
// (Xendit) and turns the provider's notifications into order status changes.
package payment

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

type InvoiceStatus string

const (
	InvoicePending InvoiceStatus = "PENDING"
	InvoicePaid    InvoiceStatus = "PAID"
	InvoiceSettled InvoiceStatus = "SETTLED" // paid, and the funds reached the merchant balance
	InvoiceExpired InvoiceStatus = "EXPIRED"
)

// Invoice is a provider-neutral view of a hosted payment page.
type Invoice struct {
	ID            string // the provider's invoice ID
	ExternalID    string // our payment ID, sent when the invoice was created
	Status        InvoiceStatus
	Amount        int64
	PaidAmount    int64
	PaymentMethod string
	PaidAt        *time.Time
	CheckoutURL   string
	ExpiresAt     *time.Time
	Raw           json.RawMessage // the provider's original JSON, kept for the audit trail
}

type InvoiceRequest struct {
	ExternalID  string
	Amount      int64
	PayerEmail  string
	Description string
	Duration    time.Duration
	SuccessURL  string
	FailureURL  string
}

type Provider interface {
	Name() string
	CreateInvoice(ctx context.Context, req InvoiceRequest) (Invoice, error)
	GetInvoice(ctx context.Context, id string) (Invoice, error)
}

// ErrProvider wraps any failure talking to the payment provider.
var ErrProvider = errors.New("payment provider error")
