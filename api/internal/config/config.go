package config

import (
	"errors"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
)

type Config struct {
	AppEnv      string        `env:"APP_ENV" envDefault:"development"`
	HTTPAddr    string        `env:"HTTP_ADDR" envDefault:":8080"`
	DatabaseURL string        `env:"DATABASE_URL,required"`
	JWTSecret   string        `env:"JWT_SECRET,required"`
	JWTTTL      time.Duration `env:"JWT_TTL" envDefault:"24h"`
	CORSOrigins []string      `env:"CORS_ORIGINS" envSeparator:"," envDefault:"http://localhost:3001"`
	// Proxies allowed to report the client IP in X-Forwarded-For: the Next.js server.
	TrustedProxies []string `env:"TRUSTED_PROXIES" envSeparator:"," envDefault:"127.0.0.1,::1"`
	CookieSecure   bool     `env:"COOKIE_SECURE" envDefault:"false"`

	// Per client IP. A rate of 0 turns that limit off.
	APIRatePerSecond  float64 `env:"API_RATE_PER_SECOND" envDefault:"20"`
	APIBurst          int     `env:"API_BURST" envDefault:"40"`
	AuthRatePerMinute float64 `env:"AUTH_RATE_PER_MINUTE" envDefault:"5"`
	AuthBurst         int     `env:"AUTH_BURST" envDefault:"5"`
	MaxBodyBytes      int64   `env:"MAX_BODY_BYTES" envDefault:"1048576"`
	// Send Strict-Transport-Security. Enable only when served over HTTPS.
	HSTS bool `env:"HSTS" envDefault:"false"`
}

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
	return cfg, nil
}
