package server_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"escrow-marketplace/api/internal/config"
	"escrow-marketplace/api/internal/server"
)

const webOrigin = "http://localhost:3001"

func raw(t *testing.T, h http.Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// The web app calls the API from another origin (domain.com -> api.domain.com).
func TestCrossOriginRules(t *testing.T) {
	fresh(t)

	pre := raw(t, router, "OPTIONS", "/api/v1/auth/login", "", map[string]string{
		"Origin":                         webOrigin,
		"Access-Control-Request-Method":  "POST",
		"Access-Control-Request-Headers": "content-type",
	})
	if pre.Code != http.StatusNoContent ||
		pre.Header().Get("Access-Control-Allow-Origin") != webOrigin ||
		pre.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatalf("preflight from the web app: %d %v", pre.Code, pre.Header())
	}

	res := raw(t, router, "GET", "/api/v1/listings", "", map[string]string{"Origin": webOrigin})
	if res.Code != 200 || res.Header().Get("Access-Control-Allow-Origin") != webOrigin {
		t.Fatalf("GET from the web app: %d %v", res.Code, res.Header())
	}
	if !strings.Contains(res.Header().Get("Access-Control-Expose-Headers"), "X-Request-Id") {
		t.Errorf("the web app should be able to read X-Request-ID, got %q", res.Header().Get("Access-Control-Expose-Headers"))
	}

	// Another site cannot use the session cookie: its preflight and its writes are refused (CSRF).
	evil := map[string]string{"Origin": "https://evil.example"}
	if rec := raw(t, router, "OPTIONS", "/api/v1/orders", "", map[string]string{
		"Origin": "https://evil.example", "Access-Control-Request-Method": "POST",
	}); rec.Code != http.StatusForbidden || rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("preflight from another site: %d %v", rec.Code, rec.Header())
	}
	if rec := raw(t, router, "POST", "/api/v1/auth/logout", "", evil); rec.Code != http.StatusForbidden {
		t.Errorf("simple cross-site POST (like a form) must be refused, got %d", rec.Code)
	}
	if rec := raw(t, router, "POST", "/api/v1/auth/login", `{"email":"a@b.co","password":"x"}`,
		map[string]string{"Origin": "null"}); rec.Code != http.StatusForbidden {
		t.Errorf("opaque origin (sandboxed iframe) must be refused, got %d", rec.Code)
	}

	// Clients without an Origin header (curl, servers, these tests) are not browsers
	// and cannot carry a victim's cookie, so they go through normally.
	if rec := raw(t, router, "GET", "/api/v1/listings", "", nil); rec.Code != 200 {
		t.Errorf("no Origin header: %d", rec.Code)
	}
}

func TestClientIPHeader(t *testing.T) {
	fresh(t)
	build := func(header string) http.Handler {
		return server.NewRouter(config.Config{
			JWTSecret:         "integration-test-secret-at-least-32-chars",
			JWTTTL:            time.Hour,
			CORSOrigins:       []string{webOrigin},
			ClientIPHeader:    header,
			AuthRatePerMinute: 1,
			AuthBurst:         1,
		}, pool)
	}
	login := func(h http.Handler, clientIP string) int {
		return raw(t, h, "POST", "/api/v1/auth/login", `{"email":"nobody@test.dev","password":"wrong-password"}`,
			map[string]string{"Fly-Client-IP": clientIP}).Code
	}

	// Behind the platform, each real client gets its own bucket.
	fly := build("Fly-Client-IP")
	if a, b, a2 := login(fly, "203.0.113.1"), login(fly, "203.0.113.2"), login(fly, "203.0.113.1"); a != 401 || b != 401 || a2 != 429 {
		t.Errorf("with CLIENT_IP_HEADER: got %d %d %d, want 401 401 429", a, b, a2)
	}

	// Without it, the header is ignored, so a client cannot fake its way to a fresh bucket.
	direct := build("")
	if a, b := login(direct, "203.0.113.1"), login(direct, "203.0.113.2"); a != 401 || b != 429 {
		t.Errorf("without CLIENT_IP_HEADER: got %d %d, want 401 429", a, b)
	}
}
