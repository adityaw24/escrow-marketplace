// Package payout sends sellers' earnings to their bank account or e-wallet
// through a payout provider (Xendit), keeping the ledger in step with every
// status the provider reports.
package payout

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// Our payout statuses.
const (
	StatusPending    = "pending"    // recorded, not yet accepted by the provider
	StatusProcessing = "processing" // accepted, on its way
	StatusSucceeded  = "succeeded"
	StatusFailed     = "failed"   // never went out; the money is back in the seller's balance
	StatusReversed   = "reversed" // went out, then the bank returned it; back in the balance
)

// Transfer is a provider-neutral view of a payout at the provider.
type Transfer struct {
	ID               string // the provider's payout ID
	ReferenceID      string // our payout ID, sent when the payout was created
	Status           string // the provider's status, upper case: ACCEPTED, SUCCEEDED, ...
	Amount           int64
	FailureCode      string
	EstimatedArrival *time.Time
	Raw              json.RawMessage // the provider's original JSON, kept for the audit trail
}

type Request struct {
	ReferenceID       string // also the idempotency key: retrying never sends money twice
	ChannelCode       string
	AccountNumber     string
	AccountHolderName string
	Amount            int64
	Description       string
}

type Provider interface {
	Name() string
	CreatePayout(ctx context.Context, req Request) (Transfer, error)
	GetPayout(ctx context.Context, id string) (Transfer, error)
	// FindPayout looks a payout up by our reference ID. It returns nil if the provider has none.
	FindPayout(ctx context.Context, referenceID string) (*Transfer, error)
}

var (
	// ErrProvider means the outcome is unknown (timeout, 5xx): the payout may
	// or may not exist, so it stays pending and the reconciler checks later.
	ErrProvider = errors.New("payout provider error")
	// ErrRejected means the provider refused the request, so no money moved.
	ErrRejected = errors.New("payout rejected by provider")
	// ErrDuplicate means a payout with this reference already exists at the provider.
	ErrDuplicate = errors.New("payout already exists at provider")
	// ErrNoSuchPayout means the provider has no payout with the ID we asked for.
	ErrNoSuchPayout = errors.New("no such payout at provider")
)

// RejectedError carries the provider's error code for a refused payout.
type RejectedError struct{ Code, Message string }

func (e *RejectedError) Error() string { return "payout rejected: " + e.Code + ": " + e.Message }
func (e *RejectedError) Unwrap() error { return ErrRejected }

// localStatus maps a provider status to ours. ok is false for statuses we do not act on.
func localStatus(providerStatus string) (string, bool) {
	switch providerStatus {
	case "ACCEPTED", "REQUESTED":
		return StatusProcessing, true
	case "SUCCEEDED":
		return StatusSucceeded, true
	case "FAILED", "CANCELLED":
		return StatusFailed, true
	case "REVERSED":
		return StatusReversed, true
	}
	return "", false
}
