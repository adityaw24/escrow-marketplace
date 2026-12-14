package payout

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Xendit talks to the Xendit Payouts API (POST /v2/payouts).
type Xendit struct {
	secretKey string
	baseURL   string
	http      *http.Client
}

func NewXendit(secretKey, baseURL string) *Xendit {
	return &Xendit{
		secretKey: secretKey,
		baseURL:   strings.TrimRight(baseURL, "/"),
		http:      &http.Client{Timeout: 20 * time.Second},
	}
}

func (x *Xendit) Name() string { return "xendit" }

type xenditPayout struct {
	ID                   string  `json:"id"`
	ReferenceID          string  `json:"reference_id"`
	Status               string  `json:"status"`
	Amount               float64 `json:"amount"`
	Currency             string  `json:"currency"`
	FailureCode          string  `json:"failure_code"`
	EstimatedArrivalTime string  `json:"estimated_arrival_time"`
}

type xenditError struct {
	ErrorCode string `json:"error_code"`
	Message   string `json:"message"`
}

func (x *Xendit) CreatePayout(ctx context.Context, req Request) (Transfer, error) {
	body := map[string]any{
		"reference_id": req.ReferenceID,
		"channel_code": req.ChannelCode,
		"channel_properties": map[string]string{
			"account_holder_name": req.AccountHolderName,
			"account_number":      req.AccountNumber,
		},
		"amount":   req.Amount,
		"currency": "IDR",
	}
	if req.Description != "" {
		body["description"] = req.Description
	}
	raw, err := x.do(ctx, http.MethodPost, "/v2/payouts", body, req.ReferenceID)
	if err != nil {
		return Transfer{}, err
	}
	return parseXenditPayout(raw)
}

func (x *Xendit) GetPayout(ctx context.Context, id string) (Transfer, error) {
	raw, err := x.do(ctx, http.MethodGet, "/v2/payouts/"+url.PathEscape(id), nil, "")
	if err != nil {
		return Transfer{}, err
	}
	return parseXenditPayout(raw)
}

func (x *Xendit) FindPayout(ctx context.Context, referenceID string) (*Transfer, error) {
	raw, err := x.do(ctx, http.MethodGet, "/v2/payouts?reference_id="+url.QueryEscape(referenceID), nil, "")
	if err != nil {
		return nil, err
	}
	var list struct {
		Data []json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("%w: invalid payout list JSON: %v", ErrProvider, err)
	}
	if len(list.Data) == 0 {
		return nil, nil
	}
	t, err := parseXenditPayout(list.Data[0])
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (x *Xendit) do(ctx context.Context, method, path string, body any, idempotencyKey string) ([]byte, error) {
	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reqBody = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, x.baseURL+path, reqBody)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(x.secretKey, "")
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if idempotencyKey != "" {
		// Xendit returns the original payout for a repeated key instead of sending money twice.
		req.Header.Set("Idempotency-key", idempotencyKey)
	}

	res, err := x.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %s %s: %v", ErrProvider, method, path, err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("%w: reading response: %v", ErrProvider, err)
	}
	if res.StatusCode < 300 {
		return raw, nil
	}

	var xe xenditError
	_ = json.Unmarshal(raw, &xe)
	switch {
	case res.StatusCode == http.StatusNotFound && method == http.MethodGet:
		return nil, fmt.Errorf("%w: %s", ErrNoSuchPayout, path)
	case res.StatusCode == http.StatusConflict:
		return nil, fmt.Errorf("%w: %s: %s", ErrDuplicate, xe.ErrorCode, xe.Message)
	case res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500 || method != http.MethodPost:
		// Busy, broken, or a lookup that failed: the payout's fate is unknown, not refused.
		return nil, fmt.Errorf("%w: %s %s returned %d %s: %s", ErrProvider, method, path, res.StatusCode, xe.ErrorCode, xe.Message)
	default:
		code := xe.ErrorCode
		if code == "" {
			code = fmt.Sprintf("HTTP_%d", res.StatusCode)
		}
		return nil, &RejectedError{Code: code, Message: xe.Message}
	}
}

func parseXenditPayout(raw []byte) (Transfer, error) {
	var xp xenditPayout
	if err := json.Unmarshal(raw, &xp); err != nil {
		return Transfer{}, fmt.Errorf("%w: invalid payout JSON: %v", ErrProvider, err)
	}
	if xp.ID == "" || xp.Status == "" {
		return Transfer{}, fmt.Errorf("%w: payout is missing id or status", ErrProvider)
	}
	if xp.Currency != "" && xp.Currency != "IDR" {
		return Transfer{}, fmt.Errorf("%w: unexpected payout currency %q", ErrProvider, xp.Currency)
	}
	if xp.Amount < 0 || xp.Amount != math.Trunc(xp.Amount) || xp.Amount > math.MaxInt64/2 {
		return Transfer{}, fmt.Errorf("%w: invalid IDR amount %v", ErrProvider, xp.Amount)
	}
	t := Transfer{
		ID:          xp.ID,
		ReferenceID: xp.ReferenceID,
		Status:      strings.ToUpper(xp.Status),
		Amount:      int64(xp.Amount),
		FailureCode: xp.FailureCode,
		Raw:         json.RawMessage(raw),
	}
	if ts, err := time.Parse(time.RFC3339, xp.EstimatedArrivalTime); err == nil {
		t.EstimatedArrival = &ts
	}
	return t, nil
}

// WebhookPayoutID reads the payout ID from a payout webhook. The body is used
// only to learn which payout changed: its status is then fetched from Xendit,
// so a forged or replayed body cannot move money on its own.
// It accepts both the flat shape and the {"event": ..., "data": {...}} envelope.
func WebhookPayoutID(raw []byte) (string, error) {
	var w struct {
		ID   string `json:"id"`
		Data *struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &w); err != nil {
		return "", fmt.Errorf("invalid payout webhook JSON: %w", err)
	}
	if w.Data != nil && w.Data.ID != "" {
		return w.Data.ID, nil
	}
	if w.ID != "" {
		return w.ID, nil
	}
	return "", fmt.Errorf("payout webhook has no payout id")
}
