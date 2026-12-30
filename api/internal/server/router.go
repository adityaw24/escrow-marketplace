package server

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"escrow-marketplace/api/internal/admin"
	"escrow-marketplace/api/internal/auth"
	"escrow-marketplace/api/internal/chat"
	"escrow-marketplace/api/internal/config"
	"escrow-marketplace/api/internal/db"
	"escrow-marketplace/api/internal/httpx"
	"escrow-marketplace/api/internal/listing"
	"escrow-marketplace/api/internal/mail"
	"escrow-marketplace/api/internal/middleware"
	"escrow-marketplace/api/internal/order"
	"escrow-marketplace/api/internal/payment"
	"escrow-marketplace/api/internal/payout"
	"escrow-marketplace/api/internal/whatsapp"
)

type options struct {
	payments payment.Provider
	payouts  payout.Provider
	chatHub  *chat.Hub
	mailer   mail.Sender
	whatsapp whatsapp.Sender
}

type Option func(*options)

// WithPaymentProvider takes real payments through p. Without it, payments
// are simulated in development and unavailable elsewhere.
func WithPaymentProvider(p payment.Provider) Option {
	return func(o *options) { o.payments = p }
}

// WithChatHub streams chat messages live. The caller runs the hub. Without
// it, messages can be sent and listed but not streamed.
func WithChatHub(h *chat.Hub) Option {
	return func(o *options) { o.chatHub = h }
}

// WithPayoutProvider sends sellers' payouts through p. Without it, payouts
// are simulated in development and unavailable elsewhere.
func WithPayoutProvider(p payout.Provider) Option {
	return func(o *options) { o.payouts = p }
}

// WithMailer sends email, such as verification links, through m. Without
// it, emails are written to the log.
func WithMailer(m mail.Sender) Option {
	return func(o *options) { o.mailer = m }
}

// WithWhatsApp sends verification codes through w. Without it, WhatsApp
// verification writes codes to the log in development and is off elsewhere.
func WithWhatsApp(w whatsapp.Sender) Option {
	return func(o *options) { o.whatsapp = w }
}

func NewRouter(cfg config.Config, pool *pgxpool.Pool, opts ...Option) *gin.Engine {
	var o options
	for _, opt := range opts {
		opt(&o)
	}

	if cfg.AppEnv == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	httpx.UseJSONFieldNames()

	r := gin.New()
	// Rate limits key on the client IP, so it must not be fakeable: by default
	// it is the TCP peer, and X-Forwarded-For is only read from trusted proxies.
	if err := r.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		panic(err)
	}
	if cfg.ClientIPHeader != "" {
		r.TrustedPlatform = cfg.ClientIPHeader
	}
	r.Use(
		gin.Recovery(),
		middleware.Proxy(cfg.ProxySecret, cfg.ClientIPHeader, cfg.ProxyRequired, func(path string) bool {
			// Vercel does not pass WebSockets on, so chat sockets connect here directly.
			return path == "/healthz" || strings.HasPrefix(path, "/api/v1/orders/") && strings.HasSuffix(path, "/messages/ws")
		}),
		middleware.RequestID(),
		requestLogger(),
		middleware.SecurityHeaders(cfg.HSTS),
	)
	// The web app runs on another origin (for example domain.com calling
	// api.domain.com). Requests carrying any other Origin are refused with 403,
	// which also blocks cross-site form posts and fetches (CSRF).
	r.Use(cors.New(cors.Config{
		AllowOrigins:     cfg.CORSOrigins,
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE"},
		AllowHeaders:     []string{"Content-Type", middleware.RequestIDHeader},
		ExposeHeaders:    []string{middleware.RequestIDHeader, "Retry-After"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	queries := db.New(pool)
	tokens := auth.NewTokenManager(cfg.JWTSecret, cfg.JWTTTL)
	whatsAppSender := o.whatsapp
	if whatsAppSender == nil && cfg.AppEnv == "development" {
		whatsAppSender = whatsapp.LogSender{}
	}
	authService := auth.NewService(queries, tokens, auth.Verification{
		Mailer: o.mailer, WebURL: cfg.WebURL, TTL: cfg.EmailVerificationTTL,
		WhatsApp: whatsAppSender, CodeTTL: cfg.WhatsAppCodeTTL,
	})
	authHandler := auth.NewHandler(authService, tokens,
		auth.CookieOptions{Secure: cfg.CookieSecure, CrossSite: cfg.CookieCrossSite})
	listingHandler := listing.NewHandler(listing.NewService(queries))
	simulatePayments := cfg.AppEnv == "development" && o.payments == nil
	orderHandler := order.NewHandler(order.NewService(pool, cfg.OrderSettings()), simulatePayments)
	payouts := o.payouts
	if payouts == nil && cfg.AppEnv == "development" {
		payouts = payout.NewSimulator()
	}
	payoutHandler := payout.NewHandler(payout.NewService(pool, payouts, cfg.MinPayout), cfg.XenditCallbackToken)

	r.GET("/healthz", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "db_unavailable"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	var apiLimit, authLimit, verifyLimit *middleware.KeyedLimiter
	if cfg.APIRatePerSecond > 0 {
		apiLimit = middleware.NewKeyedLimiter(cfg.APIRatePerSecond, cfg.APIBurst)
	}
	if cfg.AuthRatePerMinute > 0 {
		authLimit = middleware.NewKeyedLimiter(cfg.AuthRatePerMinute/60, cfg.AuthBurst)
	}
	if cfg.VerifyRatePerMinute > 0 {
		verifyLimit = middleware.NewKeyedLimiter(cfg.VerifyRatePerMinute/60, cfg.VerifyBurst)
	}
	maxBody := cfg.MaxBodyBytes
	if maxBody <= 0 {
		maxBody = 1 << 20
	}

	v1 := r.Group("/api/v1",
		middleware.RateLimit(apiLimit, "too many requests, slow down"),
		middleware.MaxBodySize(maxBody),
	)
	{
		// A stricter limit on login and registration slows down password guessing.
		a := v1.Group("/auth")
		guarded := middleware.RateLimit(authLimit, "too many login or registration attempts, try again later")
		a.POST("/register", guarded, authHandler.Register)
		a.POST("/login", guarded, authHandler.Login)
		// A separate limit on verifying caps the email and WhatsApp messages
		// one client can trigger, and code guesses on top of the
		// auth.MaxCodeAttempts each code allows.
		verifying := middleware.RateLimit(verifyLimit, "too many verification attempts, try again later")
		a.POST("/resend-verification", verifying, authHandler.ResendVerification)
		a.POST("/whatsapp/send-code", verifying, authHandler.SendPhoneCode)
		a.POST("/whatsapp/verify", verifying, authHandler.VerifyPhone)
		// Link tokens are 256 random bits: guessing is not a concern here.
		a.POST("/verify-email", authHandler.VerifyEmail)
		a.GET("/verification-methods", authHandler.VerificationMethods)
		a.POST("/logout", authHandler.Logout)

		v1.GET("/listings", listingHandler.Search)
		v1.GET("/listings/:id", listingHandler.Get)

		protected := v1.Group("", auth.RequireAuth(tokens))
		protected.GET("/me", authHandler.Me)
		protected.GET("/me/orders", orderHandler.List)
		protected.GET("/orders/:id", orderHandler.Get)
		protected.POST("/orders/:id/actions", orderHandler.Act)
		protected.POST("/orders", auth.RequireRole("buyer"), orderHandler.Create)

		var chatLimit *middleware.KeyedLimiter
		if cfg.ChatMessagesPerMinute > 0 {
			chatLimit = middleware.NewKeyedLimiter(cfg.ChatMessagesPerMinute/60, cfg.ChatBurst)
		}
		chatService := chat.NewService(pool)
		chatHandler := chat.NewHandler(chatService, o.chatHub, chatLimit, cfg.CORSOrigins, tokens)
		protected.GET("/orders/:id/messages", chatHandler.List)
		protected.POST("/orders/:id/messages", chatHandler.Send)
		protected.POST("/orders/:id/messages/ticket", chatHandler.Ticket)
		v1.GET("/orders/:id/messages/ws", auth.RequireTicketOrAuth(tokens), chatHandler.Stream)

		if o.payments != nil {
			paymentHandler := payment.NewHandler(
				payment.NewService(pool, o.payments, cfg.WebURL, cfg.InvoiceDuration), cfg.XenditCallbackToken)
			protected.GET("/orders/:id/payment", paymentHandler.Get)
			protected.POST("/orders/:id/payment", paymentHandler.Checkout)
			protected.POST("/orders/:id/payment/refresh", paymentHandler.Refresh)

			// Webhooks come from Xendit's servers: no session and no per-IP limit,
			// but the callback token is checked and the body size is capped.
			r.POST("/api/webhooks/xendit/invoice", middleware.MaxBodySize(maxBody), paymentHandler.XenditWebhook)
		}

		if o.payouts != nil {
			r.POST("/api/webhooks/xendit/payout", middleware.MaxBodySize(maxBody), payoutHandler.XenditWebhook)
		}

		seller := protected.Group("", auth.RequireRole("seller"))
		seller.GET("/wallet", payoutHandler.Wallet)
		seller.GET("/wallet/entries", payoutHandler.Entries)
		seller.POST("/payouts", payoutHandler.Create)

		adminHandler := admin.NewHandler(queries, chatService)
		adm := protected.Group("/admin", auth.RequireRole("admin"))
		adm.GET("/overview", adminHandler.Overview)
		adm.GET("/orders", adminHandler.Orders)
		adm.GET("/orders/:id", adminHandler.Order)
		adm.GET("/payments", adminHandler.Payments)
		adm.GET("/payouts", adminHandler.Payouts)
		adm.GET("/webhooks", adminHandler.Webhooks)
		adm.GET("/ledger", payoutHandler.LedgerBalances)

		seller.GET("/me/listings", listingHandler.Mine)
		seller.POST("/listings", listingHandler.Create)
		seller.PATCH("/listings/:id", listingHandler.Update)
		seller.DELETE("/listings/:id", listingHandler.Archive)
	}

	return r
}

func requestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		slog.Info("request",
			"method", c.Request.Method,
			"path", c.FullPath(),
			"status", c.Writer.Status(),
			"duration_ms", time.Since(start).Milliseconds(),
			"ip", c.ClientIP(),
			"request_id", c.GetString(middleware.RequestIDHeader),
		)
	}
}
