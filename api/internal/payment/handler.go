package payment

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"escrow-marketplace/api/internal/auth"
	"escrow-marketplace/api/internal/db"
	"escrow-marketplace/api/internal/httpx"
)

type Handler struct {
	svc           *Service
	callbackToken string
}

func NewHandler(svc *Service, callbackToken string) *Handler {
	return &Handler{svc: svc, callbackToken: callbackToken}
}

type Response struct {
	ID            string     `json:"id"`
	Status        string     `json:"status"`
	Amount        int64      `json:"amount"`
	CheckoutURL   *string    `json:"checkout_url"`
	PaymentMethod *string    `json:"payment_method"`
	ExpiresAt     *time.Time `json:"expires_at"`
	PaidAt        *time.Time `json:"paid_at"`
	CreatedAt     time.Time  `json:"created_at"`
}

func toResponse(p db.Payment) Response {
	r := Response{
		ID: p.ID.String(), Status: p.Status, Amount: p.Amount, PaymentMethod: p.PaymentMethod,
		ExpiresAt: p.ExpiresAt, PaidAt: p.PaidAt, CreatedAt: p.CreatedAt,
	}
	if p.Status == StatusPending {
		r.CheckoutURL = p.CheckoutUrl // only an open payment has a page to go to
	}
	return r
}

// Checkout handles POST /orders/:id/payment: returns the payment page to send the buyer to.
func (h *Handler) Checkout(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	p, err := h.svc.Checkout(c.Request.Context(), id, auth.UserID(c))
	switch {
	case err == nil:
		c.JSON(http.StatusOK, gin.H{"payment": toResponse(p)})
	case errors.Is(err, ErrNotFound):
		httpx.Error(c, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrNotBuyer):
		httpx.Error(c, http.StatusForbidden, "not_buyer", err.Error())
	case errors.Is(err, ErrNotPayable):
		httpx.Error(c, http.StatusConflict, "not_payable", err.Error())
	case errors.Is(err, ErrPaymentInProgress):
		httpx.Error(c, http.StatusConflict, "payment_in_progress", err.Error())
	case errors.Is(err, ErrProvider):
		slog.Error("creating invoice", "order_id", id, "err", err)
		httpx.Error(c, http.StatusBadGateway, "payment_provider_unavailable", "the payment provider is not responding, try again shortly")
	default:
		slog.Error("checkout failed", "order_id", id, "err", err)
		httpx.Internal(c)
	}
}

// Get handles GET /orders/:id/payment: the latest payment, or null.
func (h *Handler) Get(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	p, err := h.svc.Latest(c.Request.Context(), id, auth.UserID(c))
	h.respond(c, id, p, err)
}

func (h *Handler) respond(c *gin.Context, id uuid.UUID, p *db.Payment, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.Error(c, http.StatusNotFound, "not_found", err.Error())
	case err != nil:
		slog.Error("get payment failed", "order_id", id, "err", err)
		httpx.Internal(c)
	case p == nil:
		c.JSON(http.StatusOK, gin.H{"payment": nil})
	default:
		c.JSON(http.StatusOK, gin.H{"payment": toResponse(*p)})
	}
}

// Refresh handles POST /orders/:id/payment/refresh: like Get, but an open
// payment is first checked with the provider (see Service.Refresh).
func (h *Handler) Refresh(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	p, err := h.svc.Refresh(c.Request.Context(), id, auth.UserID(c))
	h.respond(c, id, p, err)
}

// XenditWebhook handles POST /webhooks/xendit/invoice.
// Answering non-2xx makes Xendit retry later, so only real processing
// failures return 500; anything we deliberately ignore gets 200.
func (h *Handler) XenditWebhook(c *gin.Context) {
	if !ValidCallbackToken(c.GetHeader("x-callback-token"), h.callbackToken) {
		httpx.Error(c, http.StatusUnauthorized, "invalid_callback_token", "invalid callback token")
		return
	}
	raw, err := io.ReadAll(c.Request.Body)
	if err != nil {
		httpx.BindError(c, err)
		return
	}
	inv, err := ParseXenditCallback(raw)
	if err != nil {
		slog.Warn("unreadable xendit webhook", "err", err)
		httpx.BadRequest(c, "invalid invoice callback")
		return
	}
	h.svc.recordReceipt(c.Request.Context())
	outcome, err := h.svc.Apply(c.Request.Context(), inv, "webhook")
	if err != nil {
		slog.Error("processing xendit webhook", "invoice_id", inv.ID, "err", err)
		httpx.Internal(c)
		return
	}
	c.JSON(http.StatusOK, gin.H{"outcome": outcome})
}

func parseID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Error(c, http.StatusNotFound, "not_found", ErrNotFound.Error())
		return uuid.Nil, false
	}
	return id, true
}
