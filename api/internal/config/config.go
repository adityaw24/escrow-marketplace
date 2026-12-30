package config

import (
	"errors"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"

	"escrow-marketplace/api/internal/order"
)

type Config struct {
	AppEnv      string        `env:"APP_ENV" envDefault:"development"`
	HTTPAddr    string        `env:"HTTP_ADDR" envDefault:":8080"`
	DatabaseURL string        `env:"DATABASE_URL,required"`
	JWTSecret   string        `env:"JWT_SECRET,required"`
	JWTTTL      time.Duration `env:"JWT_TTL" envDefault:"24h"`
	// The web app's origins. Browsers on any other origin cannot call the API
	// with the session cookie, and their writes are rejected (CSRF protection).
	CORSOrigins  []string `env:"CORS_ORIGINS" envSeparator:"," envDefault:"http://localhost:3001"`
	CookieSecure bool     `env:"COOKIE_SECURE" envDefault:"false"`
	// Only for a web app and API without a shared domain (*.vercel.app with
	// *.up.railway.app): send the session cookie cross-site. Needs COOKIE_SECURE.
	// With one domain (yourdomain.com and api.yourdomain.com) leave it off.
	CookieCrossSite bool `env:"COOKIE_CROSS_SITE" envDefault:"false"`

	// How to find the client IP for rate limits. By default it is the TCP peer.
	// Set ClientIPHeader when the API is only reachable through a platform that
	// sets the header itself (Railway: X-Real-IP, Fly.io: Fly-Client-IP, Cloudflare: CF-Connecting-IP).
	ClientIPHeader string `env:"CLIENT_IP_HEADER"`
	// Proxies allowed to report the client IP in X-Forwarded-For. Empty trusts none.
	TrustedProxies []string `env:"TRUSTED_PROXIES" envSeparator:","`
	// What Vercel adds to requests it passes on from the web app's address.
	// With ProxyRequired, only those requests, chat sockets and the health check are served.
	ProxySecret   string `env:"PROXY_SECRET"`
	ProxyRequired bool   `env:"PROXY_REQUIRED" envDefault:"false"`

	// Per client IP. A rate of 0 turns that limit off.
	APIRatePerSecond  float64 `env:"API_RATE_PER_SECOND" envDefault:"20"`
	APIBurst          int     `env:"API_BURST" envDefault:"40"`
	AuthRatePerMinute float64 `env:"AUTH_RATE_PER_MINUTE" envDefault:"5"`
	AuthBurst         int     `env:"AUTH_BURST" envDefault:"5"`
	// Resending links and codes and checking codes, separate from login so
	// verifying does not use up the login allowance.
	VerifyRatePerMinute float64 `env:"VERIFY_RATE_PER_MINUTE" envDefault:"10"`
	VerifyBurst         int     `env:"VERIFY_BURST" envDefault:"10"`
	MaxBodyBytes        int64   `env:"MAX_BODY_BYTES" envDefault:"1048576"`
	// Send Strict-Transport-Security. Enable only when served over HTTPS.
	HSTS bool `env:"HSTS" envDefault:"false"`

	// Xendit. Without a secret key, payments are simulated (development only).
	XenditSecretKey     string `env:"XENDIT_SECRET_KEY"`
	XenditCallbackToken string `env:"XENDIT_CALLBACK_TOKEN"`
	XenditBaseURL       string `env:"XENDIT_BASE_URL" envDefault:"https://api.xendit.co"`
	// Where Xendit sends the buyer after paying: WebURL + /orders/<id>.
	WebURL                string        `env:"WEB_URL" envDefault:"http://localhost:3001"`
	InvoiceDuration       time.Duration `env:"INVOICE_DURATION" envDefault:"24h"`
	PaymentReconcileEvery time.Duration `env:"PAYMENT_RECONCILE_EVERY" envDefault:"1m"`

	// Payouts to sellers use their own key, with the money-out permission, so the
	// payment key cannot send money. Without it, payouts are simulated in
	// development and unavailable elsewhere. Webhooks use XENDIT_CALLBACK_TOKEN.
	XenditPayoutSecretKey string `env:"XENDIT_PAYOUT_SECRET_KEY"`
	// The platform's cut of each order in basis points: 500 is 5%.
	PlatformFeeBPS int64 `env:"PLATFORM_FEE_BPS" envDefault:"500"`
	// Smallest payout, in rupiah.
	MinPayout int64 `env:"MIN_PAYOUT" envDefault:"10000"`

	// Order deadlines, enforced by a background job every JobsEvery.
	// An unpaid order is cancelled after OrderPaymentWindow (longer than the
	// invoice, so an open payment page never outlives its order). A delivery
	// the buyer does not answer is accepted for them after AutoAcceptAfter.
	OrderPaymentWindow time.Duration `env:"ORDER_PAYMENT_WINDOW" envDefault:"25h"`
	AutoAcceptAfter    time.Duration `env:"AUTO_ACCEPT_AFTER" envDefault:"72h"`
	JobsEvery          time.Duration `env:"JOBS_EVERY" envDefault:"1m"`

	// Email, for verification links. Gmail: SMTP_HOST=smtp.gmail.com,
	// SMTP_PORT=587, SMTP_USERNAME the address, SMTP_PASSWORD an app password
	// (Google Account > Security > App passwords, needs 2-Step Verification).
	// Without SMTP_HOST, emails are written to the log (development only).
	SMTPHost     string `env:"SMTP_HOST"`
	SMTPPort     int    `env:"SMTP_PORT" envDefault:"587"`
	SMTPUsername string `env:"SMTP_USERNAME"`
	SMTPPassword string `env:"SMTP_PASSWORD"`
	// The sender, such as "Escrow Marketplace <you@gmail.com>". Defaults to SMTP_USERNAME.
	MailFrom string `env:"MAIL_FROM"`
	// How long an email verification link works.
	EmailVerificationTTL time.Duration `env:"EMAIL_VERIFICATION_TTL" envDefault:"24h"`

	// WhatsApp verification codes through Meta's WhatsApp Cloud API. Optional:
	// without WHATSAPP_ACCESS_TOKEN, accounts verify by email only (in
	// development, codes are written to the log instead).
	WhatsAppAPIURL        string `env:"WHATSAPP_API_URL" envDefault:"https://graph.facebook.com/v23.0"`
	WhatsAppAccessToken   string `env:"WHATSAPP_ACCESS_TOKEN"`
	WhatsAppPhoneNumberID string `env:"WHATSAPP_PHONE_NUMBER_ID"`
	// An approved template in the Authentication category, with a copy-code button.
	WhatsAppTemplate     string        `env:"WHATSAPP_TEMPLATE" envDefault:"verification_code"`
	WhatsAppTemplateLang string        `env:"WHATSAPP_TEMPLATE_LANG" envDefault:"en_US"`
	WhatsAppCodeTTL      time.Duration `env:"WHATSAPP_CODE_TTL" envDefault:"10m"`

	// Chat messages a user may send per minute (with a burst of ChatBurst). 0 turns the limit off.
	ChatMessagesPerMinute float64 `env:"CHAT_MESSAGES_PER_MINUTE" envDefault:"30"`
	ChatBurst             int     `env:"CHAT_BURST" envDefault:"10"`
}

// OrderSettings are the order terms taken from the config.
func (c Config) OrderSettings() order.Settings {
	return order.Settings{
		FeeBPS:          c.PlatformFeeBPS,
		PaymentWindow:   c.OrderPaymentWindow,
		AutoAcceptAfter: c.AutoAcceptAfter,
	}
}

// PaymentsEnabled reports whether real payments through Xendit are configured.
func (c Config) PaymentsEnabled() bool { return c.XenditSecretKey != "" }

// PayoutsEnabled reports whether real payouts through Xendit are configured.
func (c Config) PayoutsEnabled() bool { return c.XenditPayoutSecretKey != "" }

// MailEnabled reports whether email is sent through SMTP.
func (c Config) MailEnabled() bool { return c.SMTPHost != "" }

// WhatsAppEnabled reports whether verification codes are sent over WhatsApp.
func (c Config) WhatsAppEnabled() bool { return c.WhatsAppAccessToken != "" }

// Load reads .env (if present) and then the process environment.
func Load() (Config, error) {
	_ = godotenv.Load()

	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		return cfg, err
	}
	if len(cfg.JWTSecret) < 32 {
		return cfg, errors.New("JWT_SECRET must be at least 32 characters")
	}
	if cfg.ProxySecret != "" && (len(cfg.ProxySecret) < 32 || cfg.ClientIPHeader == "") {
		return cfg, errors.New("PROXY_SECRET must be at least 32 characters and needs CLIENT_IP_HEADER")
	}
	if cfg.ProxyRequired && cfg.ProxySecret == "" {
		return cfg, errors.New("PROXY_REQUIRED needs PROXY_SECRET")
	}
	if cfg.XenditSecretKey != "" && cfg.XenditCallbackToken == "" {
		return cfg, errors.New("XENDIT_CALLBACK_TOKEN is required with XENDIT_SECRET_KEY, or webhooks cannot be verified")
	}
	if cfg.XenditPayoutSecretKey != "" && cfg.XenditCallbackToken == "" {
		return cfg, errors.New("XENDIT_CALLBACK_TOKEN is required with XENDIT_PAYOUT_SECRET_KEY, or webhooks cannot be verified")
	}
	if cfg.PlatformFeeBPS < 0 || cfg.PlatformFeeBPS > 5000 {
		return cfg, errors.New("PLATFORM_FEE_BPS must be between 0 and 5000 (50%)")
	}
	if cfg.CookieCrossSite && !cfg.CookieSecure {
		return cfg, errors.New("COOKIE_CROSS_SITE needs COOKIE_SECURE=true: browsers drop SameSite=None cookies without Secure")
	}
	if cfg.OrderPaymentWindow <= cfg.InvoiceDuration {
		return cfg, errors.New("ORDER_PAYMENT_WINDOW must be longer than INVOICE_DURATION, or orders could be cancelled while their payment page is still open")
	}
	if cfg.MinPayout < 1 {
		return cfg, errors.New("MIN_PAYOUT must be at least 1")
	}
	if cfg.MailFrom == "" {
		cfg.MailFrom = cfg.SMTPUsername
	}
	if cfg.SMTPHost != "" && cfg.MailFrom == "" {
		return cfg, errors.New("MAIL_FROM or SMTP_USERNAME is required with SMTP_HOST")
	}
	if cfg.SMTPUsername != "" && cfg.SMTPPassword == "" {
		return cfg, errors.New("SMTP_PASSWORD is required with SMTP_USERNAME")
	}
	if cfg.EmailVerificationTTL < time.Minute {
		return cfg, errors.New("EMAIL_VERIFICATION_TTL must be at least 1m")
	}
	if cfg.WhatsAppAccessToken != "" && (cfg.WhatsAppPhoneNumberID == "" || cfg.WhatsAppTemplate == "") {
		return cfg, errors.New("WHATSAPP_PHONE_NUMBER_ID and WHATSAPP_TEMPLATE are required with WHATSAPP_ACCESS_TOKEN")
	}
	if cfg.WhatsAppCodeTTL < time.Minute || cfg.WhatsAppCodeTTL > time.Hour {
		return cfg, errors.New("WHATSAPP_CODE_TTL must be between 1m and 1h")
	}
	if cfg.SMTPHost == "" && cfg.AppEnv == "production" {
		return cfg, errors.New("SMTP_HOST is required in production, or new users cannot verify their email")
	}
	if cfg.XenditSecretKey == "" && cfg.AppEnv == "production" {
		return cfg, errors.New("XENDIT_SECRET_KEY is required in production")
	}
	return cfg, nil
}
