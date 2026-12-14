package listing

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"escrow-marketplace/api/internal/auth"
	"escrow-marketplace/api/internal/db"
	"escrow-marketplace/api/internal/httpx"
)

const categories = "design development writing marketing video other"

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

type Response struct {
	ID           string    `json:"id"`
	SellerID     string    `json:"seller_id"`
	SellerName   string    `json:"seller_name,omitempty"`
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	Category     string    `json:"category"`
	Price        int64     `json:"price"`
	DeliveryDays int32     `json:"delivery_days"`
	Status       string    `json:"status"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func fromListing(l db.Listing) Response {
	return Response{
		ID: l.ID.String(), SellerID: l.SellerID.String(), Title: l.Title, Description: l.Description,
		Category: l.Category, Price: l.Price, DeliveryDays: l.DeliveryDays, Status: l.Status,
		CreatedAt: l.CreatedAt, UpdatedAt: l.UpdatedAt,
	}
}

func fromActiveRow(l db.GetActiveListingRow) Response {
	r := fromListing(db.Listing{
		ID: l.ID, SellerID: l.SellerID, Title: l.Title, Description: l.Description, Category: l.Category,
		Price: l.Price, DeliveryDays: l.DeliveryDays, Status: l.Status, CreatedAt: l.CreatedAt, UpdatedAt: l.UpdatedAt,
	})
	r.SellerName = l.SellerName
	return r
}

type searchQuery struct {
	Q        string `form:"q" binding:"max=100"`
	Category string `form:"category" binding:"omitempty,oneof=design development writing marketing video other"`
	Page     int32  `form:"page" binding:"omitempty,min=1,max=1000"`
	PageSize int32  `form:"page_size" binding:"omitempty,min=1,max=50"`
}

type createRequest struct {
	Title        string `json:"title" binding:"required,min=5,max=120"`
	Description  string `json:"description" binding:"required,min=20,max=5000"`
	Category     string `json:"category" binding:"required,oneof=design development writing marketing video other"`
	Price        int64  `json:"price" binding:"required,min=10000,max=100000000"`
	DeliveryDays int32  `json:"delivery_days" binding:"required,min=1,max=90"`
}

type updateRequest struct {
	Title        *string `json:"title" binding:"omitempty,min=5,max=120"`
	Description  *string `json:"description" binding:"omitempty,min=20,max=5000"`
	Category     *string `json:"category" binding:"omitempty,oneof=design development writing marketing video other"`
	Price        *int64  `json:"price" binding:"omitempty,min=10000,max=100000000"`
	DeliveryDays *int32  `json:"delivery_days" binding:"omitempty,min=1,max=90"`
	Status       *string `json:"status" binding:"omitempty,oneof=active paused"`
}

func (r updateRequest) empty() bool {
	return r.Title == nil && r.Description == nil && r.Category == nil &&
		r.Price == nil && r.DeliveryDays == nil && r.Status == nil
}

// Search handles GET /listings (public).
func (h *Handler) Search(c *gin.Context) {
	var q searchQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		httpx.BindError(c, err)
		return
	}
	if q.Page == 0 {
		q.Page = 1
	}
	if q.PageSize == 0 {
		q.PageSize = 12
	}
	res, err := h.svc.Search(c.Request.Context(), SearchParams{Query: q.Q, Category: q.Category, Page: q.Page, PageSize: q.PageSize})
	if err != nil {
		slog.Error("search listings failed", "err", err)
		httpx.Internal(c)
		return
	}
	items := make([]Response, 0, len(res.Items))
	for _, l := range res.Items {
		items = append(items, fromActiveRow(db.GetActiveListingRow(l)))
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "page": q.Page, "page_size": q.PageSize, "total": res.Total})
}

// Get handles GET /listings/:id (public, active listings only).
func (h *Handler) Get(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	l, err := h.svc.GetActive(c.Request.Context(), id)
	if h.handleErr(c, err, "get listing") {
		return
	}
	c.JSON(http.StatusOK, gin.H{"listing": fromActiveRow(l)})
}

// Mine handles GET /me/listings (seller).
func (h *Handler) Mine(c *gin.Context) {
	ls, err := h.svc.ListBySeller(c.Request.Context(), auth.UserID(c))
	if h.handleErr(c, err, "list seller listings") {
		return
	}
	items := make([]Response, 0, len(ls))
	for _, l := range ls {
		items = append(items, fromListing(l))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// Create handles POST /listings (seller).
func (h *Handler) Create(c *gin.Context) {
	var req createRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	l, err := h.svc.Create(c.Request.Context(), db.CreateListingParams{
		SellerID: auth.UserID(c), Title: req.Title, Description: req.Description,
		Category: req.Category, Price: req.Price, DeliveryDays: req.DeliveryDays,
	})
	if h.handleErr(c, err, "create listing") {
		return
	}
	c.JSON(http.StatusCreated, gin.H{"listing": fromListing(l)})
}

// Update handles PATCH /listings/:id (owner only).
func (h *Handler) Update(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req updateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	if req.empty() {
		httpx.BadRequest(c, "nothing to update")
		return
	}
	l, err := h.svc.Update(c.Request.Context(), db.UpdateListingParams{
		ID: id, SellerID: auth.UserID(c), Title: req.Title, Description: req.Description,
		Category: req.Category, Price: req.Price, DeliveryDays: req.DeliveryDays, Status: req.Status,
	})
	if h.handleErr(c, err, "update listing") {
		return
	}
	c.JSON(http.StatusOK, gin.H{"listing": fromListing(l)})
}

// Archive handles DELETE /listings/:id (owner only). The row is kept for order history.
func (h *Handler) Archive(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if h.handleErr(c, h.svc.Archive(c.Request.Context(), id, auth.UserID(c)), "archive listing") {
		return
	}
	c.Status(http.StatusNoContent)
}

func parseID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Error(c, http.StatusNotFound, "not_found", ErrNotFound.Error())
		return uuid.Nil, false
	}
	return id, true
}

// handleErr writes the error response and reports whether there was one.
func (h *Handler) handleErr(c *gin.Context, err error, op string) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, ErrNotFound):
		httpx.Error(c, http.StatusNotFound, "not_found", err.Error())
	default:
		slog.Error(op+" failed", "err", err)
		httpx.Internal(c)
	}
	return true
}
