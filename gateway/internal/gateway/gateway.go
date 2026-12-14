// Package gateway is the single public entry point: it routes /api to the Go
// API and everything else to the Next.js app, and applies rate limits, request
// IDs, body size limits and security headers on the way.
package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"golang.org/x/time/rate"
)

type Gateway struct {
	cfg      Config
	handler  http.Handler
	clientIP func(*http.Request) string
	apiLimit *keyedLimiter
	authLim  *keyedLimiter
}

func New(cfg Config) *Gateway {
	g := &Gateway{
		cfg:      cfg,
		clientIP: clientIPFunc(cfg.TrustForwardedFor),
		apiLimit: newKeyedLimiter(rate.Limit(cfg.APIRatePerSecond), cfg.APIBurst),
		authLim:  newKeyedLimiter(rate.Limit(cfg.AuthRatePerMinute/60), cfg.AuthBurst),
	}

	api := g.newProxy("api", cfg.APIUpstream)
	web := g.newProxy("web", cfg.WebUpstream)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /gateway/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.Handle("/api/", g.apiPolicies(api))
	mux.Handle("/", web)

	g.handler = withRecover(withRequestID(withAccessLog(g.clientIP, withSecurityHeaders(cfg.HSTS, mux))))
	return g
}

func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.handler.ServeHTTP(w, r)
}

// RunJanitor drops idle rate-limit entries until ctx is cancelled.
func (g *Gateway) RunJanitor(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			g.apiLimit.sweep(now, 10*time.Minute)
			g.authLim.sweep(now, 10*time.Minute)
		}
	}
}

func isAuthAttempt(r *http.Request) bool {
	return r.Method == http.MethodPost &&
		(r.URL.Path == "/api/v1/auth/login" || r.URL.Path == "/api/v1/auth/register")
}

// apiPolicies applies the limits that only make sense for API calls.
func (g *Gateway) apiPolicies(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := g.clientIP(r)
		now := time.Now()

		if isAuthAttempt(r) {
			if ok, wait := g.authLim.reserve(ip, now); !ok {
				tooManyRequests(w, wait, "too many login or registration attempts, try again later")
				return
			}
		}
		if ok, wait := g.apiLimit.reserve(ip, now); !ok {
			tooManyRequests(w, wait, "too many requests, slow down")
			return
		}

		if r.ContentLength > g.cfg.MaxBodyBytes {
			writeJSONError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "request body is too large")
			return
		}
		// Also caps bodies without a Content-Length (chunked uploads).
		r.Body = http.MaxBytesReader(w, r.Body, g.cfg.MaxBodyBytes)
		next.ServeHTTP(w, r)
	})
}

func (g *Gateway) newProxy(name string, target *url.URL) *httputil.ReverseProxy {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = g.cfg.UpstreamHeaderTimeout

	return &httputil.ReverseProxy{
		Transport: transport,
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			// Rewrite drops any X-Forwarded-* the client sent; set our own from the real connection.
			pr.SetXForwarded()
			if g.cfg.TrustForwardedFor {
				pr.Out.Header.Set("X-Forwarded-For", g.clientIP(pr.In))
			}
			pr.Out.Host = pr.In.Host // upstreams see the public host, e.g. for absolute URLs
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			var maxBytes *http.MaxBytesError
			if errors.As(err, &maxBytes) {
				writeJSONError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "request body is too large")
				return
			}
			if errors.Is(err, context.Canceled) {
				return // the client went away; nothing to answer
			}
			slog.Error("upstream unavailable", "upstream", name, "err", err, "request_id", r.Header.Get(requestIDHeader))
			if strings.HasPrefix(r.URL.Path, "/api/") {
				writeJSONError(w, http.StatusBadGateway, "bad_gateway", "the service is temporarily unavailable")
				return
			}
			http.Error(w, "The site is temporarily unavailable. Please try again shortly.", http.StatusBadGateway)
		},
	}
}

func tooManyRequests(w http.ResponseWriter, wait time.Duration, message string) {
	w.Header().Set("Retry-After", fmt.Sprint(int(math.Ceil(wait.Seconds()))))
	writeJSONError(w, http.StatusTooManyRequests, "rate_limited", message)
}

// writeJSONError uses the same error shape as the API.
func writeJSONError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": code, "message": message}})
}
