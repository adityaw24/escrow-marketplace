package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"escrow-marketplace/api/internal/auth"
	"escrow-marketplace/api/internal/config"
	"escrow-marketplace/api/internal/db"
	"escrow-marketplace/api/internal/httpx"
	"escrow-marketplace/api/internal/listing"
	"escrow-marketplace/api/internal/middleware"
	"escrow-marketplace/api/internal/order"
)

func NewRouter(cfg config.Config, pool *pgxpool.Pool) *gin.Engine {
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
	authHandler := auth.NewHandler(auth.NewService(queries, tokens), tokens, cfg.CookieSecure)
	listingHandler := listing.NewHandler(listing.NewService(queries))
	orderHandler := order.NewHandler(order.NewService(pool), cfg.AppEnv == "development")

	r.GET("/healthz", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "db_unavailable"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	var apiLimit, authLimit *middleware.KeyedLimiter
	if cfg.APIRatePerSecond > 0 {
		apiLimit = middleware.NewKeyedLimiter(cfg.APIRatePerSecond, cfg.APIBurst)
	}
	if cfg.AuthRatePerMinute > 0 {
		authLimit = middleware.NewKeyedLimiter(cfg.AuthRatePerMinute/60, cfg.AuthBurst)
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
		a.POST("/logout", authHandler.Logout)

		v1.GET("/listings", listingHandler.Search)
		v1.GET("/listings/:id", listingHandler.Get)

		protected := v1.Group("", auth.RequireAuth(tokens))
		protected.GET("/me", authHandler.Me)
		protected.GET("/me/orders", orderHandler.List)
		protected.GET("/orders/:id", orderHandler.Get)
		protected.POST("/orders/:id/actions", orderHandler.Act)
		protected.POST("/orders", auth.RequireRole("buyer"), orderHandler.Create)

		seller := protected.Group("", auth.RequireRole("seller"))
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
