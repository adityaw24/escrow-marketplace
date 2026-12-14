package server_test

import (
	"strings"
	"testing"
	"time"

	"escrow-marketplace/api/internal/config"
	"escrow-marketplace/api/internal/server"
)

func TestSessionCookieAttributes(t *testing.T) {
	fresh(t)
	signUp(t, "buyer@test.dev", "buyer")
	login := `{"email":"buyer@test.dev","password":"password123"}`
	base := config.Config{
		AppEnv: "development", JWTSecret: "integration-test-secret-at-least-32-chars", JWTTTL: time.Hour,
		CORSOrigins: []string{webOrigin},
	}

	// One domain: a first-party cookie, never sent on cross-site requests.
	rec := raw(t, router, "POST", "/api/v1/auth/login", login, nil)
	if c := rec.Header().Get("Set-Cookie"); !strings.Contains(c, "HttpOnly") || !strings.Contains(c, "SameSite=Lax") ||
		strings.Contains(c, "Partitioned") {
		t.Fatalf("same-site cookie: %s", c)
	}

	// No shared domain: sent cross-site, partitioned to the web app's site.
	cross := base
	cross.CookieSecure, cross.CookieCrossSite = true, true
	rec = raw(t, server.NewRouter(cross, pool), "POST", "/api/v1/auth/login", login, nil)
	c := rec.Header().Get("Set-Cookie")
	for _, want := range []string{"HttpOnly", "Secure", "SameSite=None", "Partitioned"} {
		if !strings.Contains(c, want) {
			t.Fatalf("cross-site cookie lacks %s: %s", want, c)
		}
	}
	rec = raw(t, server.NewRouter(cross, pool), "POST", "/api/v1/auth/logout", "", nil)
	if c := rec.Header().Get("Set-Cookie"); !strings.Contains(c, "Max-Age=0") || !strings.Contains(c, "Partitioned") {
		t.Fatalf("logout must clear the same partitioned cookie: %s", c)
	}
}
