package gateway

import (
	"net/url"
	"time"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	Addr        string   `env:"GATEWAY_ADDR" envDefault:":8000"`
	APIUpstream *url.URL `env:"API_UPSTREAM" envDefault:"http://localhost:8080"`
	WebUpstream *url.URL `env:"WEB_UPSTREAM" envDefault:"http://localhost:3001"`

	// Per client IP, for every /api request.
	APIRatePerSecond float64 `env:"API_RATE_PER_SECOND" envDefault:"20"`
	APIBurst         int     `env:"API_BURST" envDefault:"40"`
	// Per client IP, for login and registration only, to slow down password guessing.
	AuthRatePerMinute float64 `env:"AUTH_RATE_PER_MINUTE" envDefault:"5"`
	AuthBurst         int     `env:"AUTH_BURST" envDefault:"5"`

	MaxBodyBytes          int64         `env:"MAX_BODY_BYTES" envDefault:"1048576"`
	UpstreamHeaderTimeout time.Duration `env:"UPSTREAM_HEADER_TIMEOUT" envDefault:"30s"`

	// Only enable behind a load balancer that sets X-Forwarded-For itself.
	// Otherwise clients could fake their IP and dodge the rate limits.
	TrustForwardedFor bool `env:"TRUST_FORWARDED_FOR" envDefault:"false"`
	// Send Strict-Transport-Security. Enable only when served over HTTPS.
	HSTS bool `env:"HSTS" envDefault:"false"`
}

func LoadConfig() (Config, error) {
	var cfg Config
	err := env.Parse(&cfg)
	return cfg, err
}
