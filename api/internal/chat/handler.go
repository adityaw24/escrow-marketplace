package chat

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"escrow-marketplace/api/internal/auth"
	"escrow-marketplace/api/internal/httpx"
	"escrow-marketplace/api/internal/middleware"
)

const (
	pingEvery     = 25 * time.Second // keeps proxies from closing an idle socket
	writeTimeout  = 10 * time.Second
	maxStreamTime = time.Hour // then the browser reconnects, and access is checked again
)

type Handler struct {
	svc            *Service
	hub            *Hub
	limiter        *middleware.KeyedLimiter
	originPatterns []string
	tokens         *auth.TokenManager
}

// NewHandler serves the chat. hub may be nil: messages still work, without
// the live stream. limiter caps messages per user; nil turns the cap off.
func NewHandler(svc *Service, hub *Hub, limiter *middleware.KeyedLimiter, allowedOrigins []string, tokens *auth.TokenManager) *Handler {
	return &Handler{svc: svc, hub: hub, limiter: limiter, originPatterns: originHosts(allowedOrigins), tokens: tokens}
}

// originHosts turns "https://yourdomain.com" into "yourdomain.com", the form
// the WebSocket origin check compares against.
func originHosts(origins []string) []string {
	var hosts []string
	for _, o := range origins {
		if u, err := url.Parse(o); err == nil && u.Host != "" {
			hosts = append(hosts, u.Host)
		}
	}
	return hosts
}

// List handles GET /orders/:id/messages?after=<id>.
func (h *Handler) List(c *gin.Context) {
	orderID, ok := h.authorize(c)
	if !ok {
		return
	}
	after, _ := strconv.ParseInt(c.Query("after"), 10, 64)
	msgs, err := h.svc.After(c.Request.Context(), orderID, after)
	if err != nil {
		slog.Error("list messages", "order_id", orderID, "err", err)
		httpx.Internal(c)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": msgs})
}

type sendRequest struct {
	Body string `json:"body" binding:"required"`
}

// Send handles POST /orders/:id/messages.
func (h *Handler) Send(c *gin.Context) {
	orderID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Error(c, http.StatusNotFound, "not_found", ErrNotFound.Error())
		return
	}
	var req sendRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	userID := auth.UserID(c)
	if h.limiter != nil {
		if ok, wait := h.limiter.Allow(userID.String(), time.Now()); !ok {
			c.Header("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
			httpx.Error(c, http.StatusTooManyRequests, "rate_limited", "you are sending messages too fast")
			return
		}
	}
	id, err := h.svc.Send(c.Request.Context(), orderID, userID, req.Body)
	switch {
	case err == nil:
		c.JSON(http.StatusCreated, gin.H{"id": id})
	case errors.Is(err, ErrNotFound):
		httpx.Error(c, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrEmpty), errors.Is(err, ErrTooLong):
		httpx.Error(c, http.StatusUnprocessableEntity, "invalid_message", err.Error())
	case errors.Is(err, ErrOrderShut):
		httpx.Error(c, http.StatusConflict, "chat_closed", err.Error())
	default:
		slog.Error("send message", "order_id", orderID, "err", err)
		httpx.Internal(c)
	}
}

// Ticket handles POST /orders/:id/messages/ticket: a short-lived pass for Stream.
func (h *Handler) Ticket(c *gin.Context) {
	if _, ok := h.authorize(c); !ok {
		return
	}
	ticket, err := h.tokens.IssueTicket(auth.UserID(c), c.Param("id"))
	if err != nil {
		slog.Error("issue chat ticket", "err", err)
		httpx.Internal(c)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ticket": ticket})
}

type event struct {
	Type    string  `json:"type"`
	Message Message `json:"message"`
}

// Stream handles GET /orders/:id/messages/ws?after=<id>: a WebSocket that
// first sends the messages after <id>, then each new one as it arrives.
func (h *Handler) Stream(c *gin.Context) {
	orderID, ok := h.authorize(c)
	if !ok {
		return
	}
	if h.hub == nil {
		httpx.Error(c, http.StatusServiceUnavailable, "chat_stream_unavailable", "live chat is not available")
		return
	}
	after, _ := strconv.ParseInt(c.Query("after"), 10, 64)

	// The HTTP server's read and write timeouts do not apply after the upgrade
	// (net/http clears the deadlines on hijack); pings and per-write timeouts
	// take over. A test holds a socket open past both timeouts.
	// Cross-site WebSocket hijacking: browsers send cookies on WebSocket
	// handshakes from any site, and CORS does not apply to them, so the
	// origin is checked here against the web app's origins.
	conn, err := websocket.Accept(c.Writer, c.Request, &websocket.AcceptOptions{OriginPatterns: h.originPatterns})
	if err != nil {
		return // Accept has already answered the request
	}
	defer conn.CloseNow() //nolint:errcheck // best effort

	poke, unsubscribe := h.hub.Subscribe(orderID)
	defer unsubscribe()

	// The client never sends messages: CloseRead handles control frames and
	// cancels ctx when the client goes away.
	ctx, cancel := context.WithTimeout(c.Request.Context(), maxStreamTime)
	defer cancel()
	ctx = conn.CloseRead(ctx)

	last := after
	flush := func() error {
		for {
			msgs, err := h.svc.After(ctx, orderID, last)
			if err != nil {
				return err
			}
			for _, m := range msgs {
				wctx, cancel := context.WithTimeout(ctx, writeTimeout)
				err := wsjson.Write(wctx, conn, event{Type: "message", Message: m})
				cancel()
				if err != nil {
					return err
				}
				last = m.ID
			}
			if len(msgs) < 200 {
				return nil
			}
		}
	}

	if err := flush(); err != nil {
		return
	}
	ping := time.NewTicker(pingEvery)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			_ = conn.Close(websocket.StatusNormalClosure, "")
			return
		case <-poke:
			if err := flush(); err != nil {
				return
			}
		case <-ping.C:
			pctx, cancel := context.WithTimeout(ctx, writeTimeout)
			err := conn.Ping(pctx)
			cancel()
			if err != nil {
				return
			}
		}
	}
}

func (h *Handler) authorize(c *gin.Context) (uuid.UUID, bool) {
	orderID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Error(c, http.StatusNotFound, "not_found", ErrNotFound.Error())
		return uuid.Nil, false
	}
	_, err = h.svc.Authorize(c.Request.Context(), orderID, auth.UserID(c))
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.Error(c, http.StatusNotFound, "not_found", err.Error())
		return uuid.Nil, false
	case err != nil:
		slog.Error("authorize chat", "order_id", orderID, "err", err)
		httpx.Internal(c)
		return uuid.Nil, false
	}
	return orderID, true
}
