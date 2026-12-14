package order

import (
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"escrow-marketplace/api/internal/auth"
	"escrow-marketplace/api/internal/db"
	"escrow-marketplace/api/internal/httpx"
)

type Handler struct {
	svc *Service
	// simulatePayments lets the buyer mark an order as paid without a payment
	// gateway. It is only enabled when APP_ENV=development, until the real
	// payment integration replaces it.
	simulatePayments bool
}

func NewHandler(svc *Service, simulatePayments bool) *Handler {
	return &Handler{svc: svc, simulatePayments: simulatePayments}
}

type Response struct {
	ID           string     `json:"id"`
	ListingID    string     `json:"listing_id"`
	BuyerID      string     `json:"buyer_id"`
	SellerID     string     `json:"seller_id"`
	Title        string     `json:"title"`
	Amount       int64      `json:"amount"`
	PlatformFee  int64      `json:"platform_fee"`
	DeliveryDays int32      `json:"delivery_days"`
	Requirements string     `json:"requirements"`
	Status       string     `json:"status"`
	MyRole       Party      `json:"my_role"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	PaidAt       *time.Time `json:"paid_at"`
	DeliveredAt  *time.Time `json:"delivered_at"`
	CompletedAt  *time.Time `json:"completed_at"`
	CancelledAt  *time.Time `json:"cancelled_at"`
	// When the order is cancelled if still unpaid, or completed if the buyer does not answer the delivery.
	PaymentDueAt    *time.Time `json:"payment_due_at"`
	AutoCompletesAt *time.Time `json:"auto_completes_at"`
}

type EventResponse struct {
	Action     string    `json:"action"`
	ActorName  string    `json:"actor_name"`
	FromStatus *string   `json:"from_status"`
	ToStatus   string    `json:"to_status"`
	Note       string    `json:"note"`
	CreatedAt  time.Time `json:"created_at"`
}

func (h *Handler) toResponse(o db.Order, role Party) Response {
	r := Response{
		ID: o.ID.String(), ListingID: o.ListingID.String(), BuyerID: o.BuyerID.String(), SellerID: o.SellerID.String(),
		Title: o.Title, Amount: o.Amount, PlatformFee: o.PlatformFee, DeliveryDays: o.DeliveryDays, Requirements: o.Requirements,
		Status: o.Status, MyRole: role, CreatedAt: o.CreatedAt, UpdatedAt: o.UpdatedAt,
		PaidAt: o.PaidAt, DeliveredAt: o.DeliveredAt, CompletedAt: o.CompletedAt, CancelledAt: o.CancelledAt,
	}
	st := h.svc.settings
	switch Status(o.Status) {
	case StatusPendingPayment:
		if st.PaymentWindow > 0 {
			t := o.CreatedAt.Add(st.PaymentWindow)
			r.PaymentDueAt = &t
		}
	case StatusDelivered:
		if st.AutoAcceptAfter > 0 && o.DeliveredAt != nil {
			t := o.DeliveredAt.Add(st.AutoAcceptAfter)
			r.AutoCompletesAt = &t
		}
	}
	return r
}

type createRequest struct {
	ListingID    string `json:"listing_id" binding:"required,uuid"`
	Requirements string `json:"requirements" binding:"max=2000"`
}

type actionRequest struct {
	Action string `json:"action" binding:"required"`
	Note   string `json:"note" binding:"max=2000"`
}

// Create handles POST /orders (buyers only).
func (h *Handler) Create(c *gin.Context) {
	var req createRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	o, err := h.svc.Create(c.Request.Context(), auth.UserID(c), uuid.MustParse(req.ListingID), req.Requirements)
	if h.handleErr(c, err, "create order") {
		return
	}
	c.JSON(http.StatusCreated, gin.H{"order": h.toResponse(o, PartyBuyer)})
}

// List handles GET /me/orders: orders where the user is the buyer or the seller.
func (h *Handler) List(c *gin.Context) {
	userID := auth.UserID(c)
	orders, err := h.svc.ListForUser(c.Request.Context(), userID)
	if h.handleErr(c, err, "list orders") {
		return
	}
	items := make([]Response, 0, len(orders))
	for _, o := range orders {
		role, _ := PartyOf(o, userID)
		items = append(items, h.toResponse(o, role))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// Get handles GET /orders/:id with the history and the actions the user can take now.
func (h *Handler) Get(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	o, party, err := h.svc.GetForUser(ctx, id, auth.UserID(c))
	if h.handleErr(c, err, "get order") {
		return
	}
	events, err := h.svc.Events(ctx, o.ID)
	if h.handleErr(c, err, "list order events") {
		return
	}
	history := make([]EventResponse, 0, len(events))
	for _, e := range events {
		name := "System"
		if e.ActorName != nil {
			name = *e.ActorName
		}
		history = append(history, EventResponse{
			Action: e.Action, ActorName: name, FromStatus: e.FromStatus, ToStatus: e.ToStatus,
			Note: e.Note, CreatedAt: e.CreatedAt,
		})
	}
	c.JSON(http.StatusOK, gin.H{
		"order":             h.toResponse(o, party),
		"available_actions": h.availableActions(Status(o.Status), party),
		"events":            history,
	})
}

// Act handles POST /orders/:id/actions with {"action": "...", "note": "..."}.
func (h *Handler) Act(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req actionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	ctx := c.Request.Context()
	userID := auth.UserID(c)
	action := Action(req.Action)
	actor := Actor{UserID: userID}

	if action == ActionPay {
		// Real payments will arrive through a verified gateway webhook instead.
		_, party, err := h.svc.GetForUser(ctx, id, userID)
		if h.handleErr(c, err, "simulate payment") {
			return
		}
		if !h.simulatePayments || party != PartyBuyer {
			h.handleErr(c, ErrNotAllowed, "simulate payment")
			return
		}
		actor = Actor{System: true}
		req.Note = "Simulated payment (development mode)"
	}

	o, err := h.svc.Perform(ctx, id, actor, action, req.Note)
	if h.handleErr(c, err, "order action") {
		return
	}
	role, _ := PartyOf(o, userID)
	c.JSON(http.StatusOK, gin.H{"order": h.toResponse(o, role), "available_actions": h.availableActions(Status(o.Status), role)})
}

func (h *Handler) availableActions(status Status, party Party) []Action {
	actions := AvailableActions(status, party)
	if h.simulatePayments && party == PartyBuyer && slices.Contains(AvailableActions(status, PartySystem), ActionPay) {
		actions = append([]Action{ActionPay}, actions...)
	}
	return actions
}

func parseID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Error(c, http.StatusNotFound, "not_found", ErrNotFound.Error())
		return uuid.Nil, false
	}
	return id, true
}

func (h *Handler) handleErr(c *gin.Context, err error, op string) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, ErrNotFound):
		httpx.Error(c, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrListingUnavailable):
		httpx.Error(c, http.StatusUnprocessableEntity, "listing_unavailable", err.Error())
	case errors.Is(err, ErrOwnListing):
		httpx.Error(c, http.StatusUnprocessableEntity, "own_listing", err.Error())
	case errors.Is(err, ErrUnknownAction):
		httpx.Error(c, http.StatusBadRequest, "unknown_action", err.Error())
	case errors.Is(err, ErrNoteRequired):
		httpx.Error(c, http.StatusBadRequest, "note_required", err.Error())
	case errors.Is(err, ErrNotAllowed):
		httpx.Error(c, http.StatusForbidden, "action_not_allowed", err.Error())
	case errors.Is(err, ErrInvalidTransition):
		httpx.Error(c, http.StatusConflict, "invalid_transition", err.Error())
	case errors.Is(err, ErrConflict):
		httpx.Error(c, http.StatusConflict, "conflict", err.Error())
	default:
		slog.Error(op+" failed", "err", err)
		httpx.Internal(c)
	}
	return true
}
