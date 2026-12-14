package middleware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"escrow-marketplace/api/internal/httpx"
)

func init() { gin.SetMode(gin.TestMode) }

func engine(t *testing.T, mw ...gin.HandlerFunc) *gin.Engine {
	t.Helper()
	r := gin.New()
	if err := r.SetTrustedProxies([]string{"127.0.0.1"}); err != nil {
		t.Fatal(err)
	}
	r.Use(mw...)
	r.Any("/*path", func(c *gin.Context) {
		var body map[string]any
		if c.Request.Method == http.MethodPost {
			if err := c.ShouldBindJSON(&body); err != nil {
				httpx.BindError(c, err)
				return
			}
		}
		c.String(http.StatusOK, c.ClientIP())
	})
	return r
}

func do(r http.Handler, method, remote string, body io.Reader, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/x", body)
	req.RemoteAddr = remote
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestRequestID(t *testing.T) {
	r := engine(t, RequestID())

	id := do(r, "GET", "192.0.2.1:1", nil, nil).Header().Get(RequestIDHeader)
	if len(id) != 24 {
		t.Errorf("want a generated 24-char id, got %q", id)
	}
	if got := do(r, "GET", "192.0.2.1:1", nil, map[string]string{RequestIDHeader: "trace-1"}).Header().Get(RequestIDHeader); got != "trace-1" {
		t.Errorf("well-formed id should be kept, got %q", got)
	}
	if got := do(r, "GET", "192.0.2.1:1", nil, map[string]string{RequestIDHeader: "has spaces"}).Header().Get(RequestIDHeader); got == "has spaces" {
		t.Error("malformed id should be replaced")
	}
}

func TestSecurityHeaders(t *testing.T) {
	h := do(engine(t, SecurityHeaders(false)), "GET", "192.0.2.1:1", nil, nil).Header()
	if h.Get("X-Content-Type-Options") != "nosniff" || h.Get("X-Frame-Options") != "DENY" {
		t.Errorf("missing security headers: %v", h)
	}
	if h.Get("Strict-Transport-Security") != "" {
		t.Error("HSTS must be off unless enabled")
	}
	if do(engine(t, SecurityHeaders(true)), "GET", "192.0.2.1:1", nil, nil).Header().Get("Strict-Transport-Security") == "" {
		t.Error("HSTS should be set when enabled")
	}
}

func TestMaxBodySize(t *testing.T) {
	r := engine(t, MaxBodySize(64))
	big := `{"text":"` + strings.Repeat("x", 200) + `"}`

	if rec := do(r, "POST", "192.0.2.1:1", strings.NewReader(`{"ok":true}`), nil); rec.Code != 200 {
		t.Errorf("small body: %d %s", rec.Code, rec.Body)
	}
	if rec := do(r, "POST", "192.0.2.1:1", strings.NewReader(big), nil); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("with Content-Length: want 413, got %d %s", rec.Code, rec.Body)
	}

	req := httptest.NewRequest("POST", "/x", io.NopCloser(strings.NewReader(big)))
	req.ContentLength = -1 // chunked: size unknown until read
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("chunked: want 413, got %d %s", rec.Code, rec.Body)
	}
}

func TestRateLimitPerIP(t *testing.T) {
	r := engine(t, RateLimit(NewKeyedLimiter(5.0/60, 5), "slow down"))

	for i := range 5 {
		if rec := do(r, "POST", "192.0.2.1:1", strings.NewReader(`{}`), nil); rec.Code != 200 {
			t.Fatalf("attempt %d: %d", i+1, rec.Code)
		}
	}
	rec := do(r, "POST", "192.0.2.1:1", strings.NewReader(`{}`), nil)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("6th attempt: want 429, got %d", rec.Code)
	}
	if ra := rec.Header().Get("Retry-After"); ra != "12" {
		t.Errorf("Retry-After: got %q, want 12 (one attempt per 12s at 5/min)", ra)
	}
	if rec := do(r, "POST", "192.0.2.2:1", strings.NewReader(`{}`), nil); rec.Code != 200 {
		t.Errorf("another client should not be limited: %d", rec.Code)
	}
}

func TestRateLimitUsesTrustedProxyOnly(t *testing.T) {
	r := engine(t, RateLimit(NewKeyedLimiter(1.0/60, 1), "slow down"))

	// A client cannot fake X-Forwarded-For to get a fresh bucket.
	for i, ip := range []string{"10.0.0.1", "10.0.0.2"} {
		rec := do(r, "GET", "192.0.2.1:1", nil, map[string]string{"X-Forwarded-For": ip})
		if body := rec.Body.String(); i == 0 && body != "192.0.2.1" {
			t.Errorf("untrusted X-Forwarded-For used as client IP: %q", body)
		}
		if i == 1 && rec.Code != http.StatusTooManyRequests {
			t.Errorf("spoofed X-Forwarded-For bypassed the limit: %d", rec.Code)
		}
	}

	// Through the trusted proxy (the Next.js server), each real client has its own bucket.
	for _, ip := range []string{"203.0.113.1", "203.0.113.2"} {
		rec := do(r, "GET", "127.0.0.1:1", nil, map[string]string{"X-Forwarded-For": ip})
		if rec.Code != 200 || rec.Body.String() != ip {
			t.Errorf("client %s behind the proxy: %d %q", ip, rec.Code, rec.Body)
		}
	}
}

func TestNilLimiterDisables(t *testing.T) {
	r := engine(t, RateLimit(nil, "slow down"))
	for range 50 {
		if rec := do(r, "GET", "192.0.2.1:1", nil, nil); rec.Code != 200 {
			t.Fatalf("disabled limiter blocked a request: %d", rec.Code)
		}
	}
}

func TestLimiterForgetsIdleClients(t *testing.T) {
	l := NewKeyedLimiter(1, 1)
	start := time.Now()
	l.Allow("old", start)
	l.Allow("new", start.Add(idleAfter+2*time.Minute))
	if l.size() != 1 {
		t.Fatalf("idle client should be dropped, %d left", l.size())
	}
}
