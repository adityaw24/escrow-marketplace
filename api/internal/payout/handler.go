package payout

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"escrow-marketplace/api/internal/auth"
	"escrow-marketplace/api/internal/db"
	"escrow-marketplace/api/internal/httpx"
	"escrow-marketplace/api/internal/ledger"
	"escrow-marketplace/api/internal/payment"
)

type Handler struct {
	svc           *Service
	callbackToken string
}

func NewHandler(svc *Service, callbackToken string) *Handler {
	return &Handler{svc: svc, callbackToken: callbackToken}
}

type Response struct {
	ID                 string     `json:"id"`
	Amount             int64      `json:"amount"`
	ChannelCode        string     `json:"channel_code"`
	AccountNumber      string     `json:"account_number"` // masked: only the last 4 digits
	AccountHolderName  string     `json:"account_holder_name"`
	Status             string     `json:"status"`
	FailureCode        *string    `json:"failure_code"`
	EstimatedArrivalAt *time.Time `json:"estimated_arrival_at"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

func toResponse(p db.Payout) Response {
	return Response{
		ID: p.ID.String(), Amount: p.Amount, ChannelCode: p.ChannelCode,
		AccountNumber: mask(p.AccountNumber), AccountHolderName: p.AccountHolderName,
		Status: p.Status, FailureCode: p.FailureCode, EstimatedArrivalAt: p.EstimatedArrivalAt,
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}

func mask(account string) string {
	if len(account) <= 4 {
		return account
	}
	return "••••" + account[len(account)-4:]
}

// Wallet handles GET /wallet: balances, payout options and recent payouts.
func (h *Handler) Wallet(c *gin.Context) {
	ctx := c.Request.Context()
	sellerID := auth.UserID(c)
	w, err := h.svc.Wallet(ctx, sellerID)
	if err != nil {
		slog.Error("get wallet", "err", err)
		httpx.Internal(c)
		return
	}
	payouts, err := h.svc.ListForSeller(ctx, sellerID)
	if err != nil {
		slog.Error("list payouts", "err", err)
		httpx.Internal(c)
		return
	}
	items := make([]Response, 0, len(payouts))
	for _, p := range payouts {
		items = append(items, toResponse(p))
	}
	c.JSON(http.StatusOK, gin.H{
		"wallet":     w,
		"min_payout": h.svc.MinPayout(),
		"enabled":    h.svc.Enabled(),
		"channels":   Channels,
		"payouts":    items,
	})
}

type EntryResponse struct {
	ID         int64     `json:"id"`
	Kind       string    `json:"kind"`
	Amount     int64     `json:"amount"` // positive: money in, negative: money out
	OrderID    *string   `json:"order_id"`
	OrderTitle *string   `json:"order_title"`
	PayoutID   *string   `json:"payout_id"`
	CreatedAt  time.Time `json:"created_at"`
}

// Entries handles GET /wallet/entries: the seller's ledger history, newest first.
func (h *Handler) Entries(c *gin.Context) {
	rows, err := h.svc.Entries(c.Request.Context(), auth.UserID(c))
	if err != nil {
		slog.Error("list wallet entries", "err", err)
		httpx.Internal(c)
		return
	}
	items := make([]EntryResponse, 0, len(rows))
	for _, r := range rows {
		e := EntryResponse{
			ID: r.ID, Kind: r.Kind, Amount: -r.Amount, // a credit to what we owe the seller is money in for them
			OrderTitle: r.OrderTitle, CreatedAt: r.CreatedAt,
		}
		if r.OrderID != nil {
			s := r.OrderID.String()
			e.OrderID = &s
		}
		if r.PayoutID != nil {
			s := r.PayoutID.String()
			e.PayoutID = &s
		}
		items = append(items, e)
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

type createRequest struct {
	Amount            int64  `json:"amount" binding:"required,gt=0"`
	ChannelCode       string `json:"channel_code" binding:"required"`
	AccountNumber     string `json:"account_number" binding:"required"`
	AccountHolderName string `json:"account_holder_name" binding:"required"`
}

// Create handles POST /payouts: withdraw from the seller's balance.
func (h *Handler) Create(c *gin.Context) {
	var req createRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	p, err := h.svc.Request(c.Request.Context(), auth.UserID(c), RequestInput{
		Amount: req.Amount, ChannelCode: req.ChannelCode,
		AccountNumber: req.AccountNumber, AccountHolderName: req.AccountHolderName,
	})
	var amountErr *AmountError
	switch {
	case err == nil:
		c.JSON(http.StatusCreated, gin.H{"payout": toResponse(p)})
	case errors.As(err, &amountErr):
		httpx.Error(c, http.StatusUnprocessableEntity, "invalid_amount", err.Error())
	case errors.Is(err, ErrInvalidChannel), errors.Is(err, ErrInvalidAccount), errors.Is(err, ErrInvalidHolderName):
		httpx.Error(c, http.StatusUnprocessableEntity, "invalid_destination", err.Error())
	case errors.Is(err, ErrInsufficientBalance):
		httpx.Error(c, http.StatusConflict, "insufficient_balance", err.Error())
	case errors.Is(err, ErrUnavailable):
		httpx.Error(c, http.StatusServiceUnavailable, "payouts_unavailable", err.Error())
	default:
		slog.Error("create payout", "err", err)
		httpx.Internal(c)
	}
}

// LedgerBalances handles GET /admin/ledger: every account's balance, and
// whether the books balance (debits equal credits).
func (h *Handler) LedgerBalances(c *gin.Context) {
	rows, err := h.svc.LedgerBalances(c.Request.Context())
	if err != nil {
		slog.Error("ledger balances", "err", err)
		httpx.Internal(c)
		return
	}
	type account struct {
		Code    string `json:"code"`
		Kind    string `json:"kind"`
		Balance int64  `json:"balance"`
	}
	items := make([]account, 0, len(rows))
	var total int64
	for _, r := range rows {
		total += r.Sum
		items = append(items, account{Code: r.Code, Kind: r.Kind, Balance: ledger.Balance(r.Kind, r.Sum)})
	}
	c.JSON(http.StatusOK, gin.H{"accounts": items, "balanced": total == 0})
}

// XenditWebhook handles POST /webhooks/xendit/payout. Only the payout ID is
// taken from the body; the status is fetched from Xendit before anything moves.
func (h *Handler) XenditWebhook(c *gin.Context) {
	if !payment.ValidCallbackToken(c.GetHeader("x-callback-token"), h.callbackToken) {
		httpx.Error(c, http.StatusUnauthorized, "invalid_callback_token", "invalid callback token")
		return
	}
	raw, err := io.ReadAll(c.Request.Body)
	if err != nil {
		httpx.BindError(c, err)
		return
	}
	id, err := WebhookPayoutID(raw)
	if err != nil {
		slog.Warn("unreadable payout webhook", "err", err)
		httpx.BadRequest(c, "invalid payout callback")
		return
	}
	h.svc.recordReceipt(c.Request.Context())
	outcome, err := h.svc.HandleWebhook(c.Request.Context(), id)
	if err != nil {
		// Non-2xx makes Xendit retry later; the reconciler also catches up.
		slog.Error("processing payout webhook", "provider_ref", id, "err", err)
		httpx.Internal(c)
		return
	}
	c.JSON(http.StatusOK, gin.H{"outcome": outcome})
}
