// Package admin serves the operator's view of the marketplace: totals, the
// books, and the orders, payments and payouts that need a person.
package admin

import (
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"escrow-marketplace/api/internal/chat"
	"escrow-marketplace/api/internal/db"
	"escrow-marketplace/api/internal/httpx"
	"escrow-marketplace/api/internal/ledger"
)

type Handler struct {
	q    *db.Queries
	chat *chat.Service
}

func NewHandler(q *db.Queries, chat *chat.Service) *Handler {
	return &Handler{q: q, chat: chat}
}

type count struct {
	Key   string `json:"key"`
	Count int64  `json:"count"`
}

type account struct {
	Code    string `json:"code"`
	Kind    string `json:"kind"`
	Balance int64  `json:"balance"`
}

// Overview handles GET /admin/overview.
func (h *Handler) Overview(c *gin.Context) {
	ctx := c.Request.Context()
	users, err := h.q.CountUsersByRole(ctx)
	if h.failed(c, err, "count users") {
		return
	}
	orders, err := h.q.CountOrdersByStatus(ctx)
	if h.failed(c, err, "count orders") {
		return
	}
	gmv, err := h.q.GrossMerchandiseValue(ctx)
	if h.failed(c, err, "gmv") {
		return
	}
	attention, err := h.q.AdminAttention(ctx)
	if h.failed(c, err, "attention") {
		return
	}
	balances, err := h.q.ListLedgerBalances(ctx)
	if h.failed(c, err, "ledger balances") {
		return
	}

	out := gin.H{"gmv": gmv, "attention": attention}
	u, o := []count{}, []count{}
	for _, r := range users {
		u = append(u, count{r.Role, r.Count})
	}
	for _, r := range orders {
		o = append(o, count{r.Status, r.Count})
	}
	accounts := []account{}
	var total, sellers int64
	for _, b := range balances {
		total += b.Sum
		bal := ledger.Balance(b.Kind, b.Sum)
		if strings.HasPrefix(b.Code, "seller:") {
			sellers += bal // one line for all sellers: there can be thousands
			continue
		}
		accounts = append(accounts, account{b.Code, b.Kind, bal})
	}
	accounts = append(accounts, account{"sellers (all)", "liability", sellers})
	out["users"], out["orders"], out["accounts"], out["balanced"] = u, o, accounts, total == 0
	c.JSON(http.StatusOK, out)
}

var (
	orderStatuses  = []string{"pending_payment", "paid", "in_progress", "delivered", "completed", "cancelled"}
	paymentStatus  = []string{"pending", "paid", "expired", "failed", "refund_required"}
	payoutStatuses = []string{"pending", "processing", "succeeded", "failed", "reversed"}
)

// statusFilter reads ?status=, refusing values that are not in allowed.
func statusFilter(c *gin.Context, allowed []string) (*string, bool) {
	return queryFilter(c, "status", allowed)
}

// queryFilter reads the ?name= filter, refusing values that are not in allowed.
func queryFilter(c *gin.Context, name string, allowed []string) (*string, bool) {
	s := c.Query(name)
	if s == "" {
		return nil, true
	}
	if !slices.Contains(allowed, s) {
		httpx.BadRequest(c, "unknown "+name)
		return nil, false
	}
	return &s, true
}

// Orders handles GET /admin/orders?status=.
func (h *Handler) Orders(c *gin.Context) {
	status, ok := statusFilter(c, orderStatuses)
	if !ok {
		return
	}
	rows, err := h.q.AdminListOrders(c.Request.Context(), status)
	if h.failed(c, err, "list orders") {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": nonNil(rows)})
}

// Order handles GET /admin/orders/:id: the order with its history, payments
// and chat, everything needed to settle a dispute.
func (h *Handler) Order(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Error(c, http.StatusNotFound, "not_found", "order not found")
		return
	}
	ctx := c.Request.Context()
	o, err := h.q.GetOrder(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(c, http.StatusNotFound, "not_found", "order not found")
		return
	}
	if h.failed(c, err, "get order") {
		return
	}
	events, err := h.q.ListOrderEvents(ctx, id)
	if h.failed(c, err, "order events") {
		return
	}
	messages, err := h.chat.After(ctx, id, 0)
	if h.failed(c, err, "order messages") {
		return
	}
	c.JSON(http.StatusOK, gin.H{"order": o, "events": nonNil(events), "messages": messages})
}

// Payments handles GET /admin/payments?status=.
func (h *Handler) Payments(c *gin.Context) {
	status, ok := statusFilter(c, paymentStatus)
	if !ok {
		return
	}
	rows, err := h.q.AdminListPayments(c.Request.Context(), status)
	if h.failed(c, err, "list payments") {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": nonNil(rows)})
}

// Payouts handles GET /admin/payouts?status=.
func (h *Handler) Payouts(c *gin.Context) {
	status, ok := statusFilter(c, payoutStatuses)
	if !ok {
		return
	}
	rows, err := h.q.AdminListPayouts(c.Request.Context(), status)
	if h.failed(c, err, "list payouts") {
		return
	}
	for i := range rows {
		rows[i].AccountNumber = mask(rows[i].AccountNumber)
	}
	c.JSON(http.StatusOK, gin.H{"items": nonNil(rows)})
}

var eventSources = []string{"webhook", "status_check", "create"}

// Webhooks handles GET /admin/webhooks?source=: when each webhook last
// arrived, and the latest notifications about invoices and payouts. It shows
// whether the URLs in the Xendit dashboard are set up and reaching the API.
func (h *Handler) Webhooks(c *gin.Context) {
	source, ok := queryFilter(c, "source", eventSources)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	invoice, err := lastWebhook(h.q.AdminLastInvoiceWebhook(ctx))
	if h.failed(c, err, "last invoice webhook") {
		return
	}
	payout, err := lastWebhook(h.q.AdminLastPayoutWebhook(ctx))
	if h.failed(c, err, "last payout webhook") {
		return
	}
	rows, err := h.q.AdminListProviderEvents(ctx, source)
	if h.failed(c, err, "list provider events") {
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"last_webhook": gin.H{"invoice": invoice, "payout": payout},
		"items":        nonNil(rows),
	})
}

// lastWebhook turns "no rows" into nil: that webhook never arrived.
func lastWebhook(t time.Time, err error) (*time.Time, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func mask(account string) string {
	if len(account) <= 4 {
		return account
	}
	return "••••" + account[len(account)-4:]
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func (h *Handler) failed(c *gin.Context, err error, op string) bool {
	if err == nil {
		return false
	}
	slog.Error("admin: "+op, "err", err)
	httpx.Internal(c)
	return true
}
