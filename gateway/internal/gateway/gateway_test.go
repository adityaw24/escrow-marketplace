package gateway

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// upstream answers with its name and the headers the gateway forwarded.
func upstream(t *testing.T, name string) *url.URL {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"upstream":   name,
			"path":       r.URL.Path,
			"request_id": r.Header.Get("X-Request-ID"),
			"xff":        r.Header.Get("X-Forwarded-For"),
			"host":       r.Host,
		})
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	return u
}

func testConfig(api, web *url.URL) Config {
	return Config{
		APIUpstream: api, WebUpstream: web,
		APIRatePerSecond: 1000, APIBurst: 1000,
		AuthRatePerMinute: 5, AuthBurst: 5,
		MaxBodyBytes:          1024,
		UpstreamHeaderTimeout: 5 * time.Second,
	}
}

func send(g http.Handler, method, path, remote string, body io.Reader, headers map[string]string) (*http.Response, map[string]string) {
	req := httptest.NewRequest(method, path, body)
	req.RemoteAddr = remote
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	g.ServeHTTP(rec, req)
	res := rec.Result()
	var out map[string]string
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res, out
}

func TestRouting(t *testing.T) {
	g := New(testConfig(upstream(t, "api"), upstream(t, "web")))
	cases := map[string]string{
		"/api/v1/listings": "api",
		"/api/":            "api",
		"/":                "web",
		"/listings/abc":    "web",
		"/apiary":          "web", // prefix match is on "/api/", not "/api"
	}
	for path, want := range cases {
		res, body := send(g, "GET", path, "192.0.2.1:1111", nil, nil)
		if res.StatusCode != 200 || body["upstream"] != want || body["path"] != path {
			t.Errorf("%s: got %d %v, want upstream %s", path, res.StatusCode, body, want)
		}
		if body["host"] != "example.com" {
			t.Errorf("%s: upstream should see the public host, got %q", path, body["host"])
		}
	}
	res, _ := send(g, "GET", "/gateway/healthz", "192.0.2.1:1111", nil, nil)
	if res.StatusCode != 200 {
		t.Errorf("healthz: %d", res.StatusCode)
	}
}

func TestSecurityHeaders(t *testing.T) {
	g := New(testConfig(upstream(t, "api"), upstream(t, "web")))
	res, _ := send(g, "GET", "/", "192.0.2.1:1111", nil, nil)
	for h, want := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options":        "DENY",
		"Referrer-Policy":        "strict-origin-when-cross-origin",
	} {
		if got := res.Header.Get(h); got != want {
			t.Errorf("%s: got %q, want %q", h, got, want)
		}
	}
	if res.Header.Get("Strict-Transport-Security") != "" {
		t.Error("HSTS must be off unless configured")
	}
}

func TestRequestID(t *testing.T) {
	g := New(testConfig(upstream(t, "api"), upstream(t, "web")))

	res, body := send(g, "GET", "/api/x", "192.0.2.1:1111", nil, nil)
	id := res.Header.Get("X-Request-ID")
	if len(id) != 24 || body["request_id"] != id {
		t.Errorf("generated id %q should be returned and forwarded, upstream saw %q", id, body["request_id"])
	}

	res, body = send(g, "GET", "/api/x", "192.0.2.1:1111", nil, map[string]string{"X-Request-ID": "trace-123"})
	if res.Header.Get("X-Request-ID") != "trace-123" || body["request_id"] != "trace-123" {
		t.Errorf("valid incoming id should be kept, got %q / %q", res.Header.Get("X-Request-ID"), body["request_id"])
	}

	res, _ = send(g, "GET", "/api/x", "192.0.2.1:1111", nil, map[string]string{"X-Request-ID": "bad id\nwith newline"})
	if got := res.Header.Get("X-Request-ID"); got == "" || strings.Contains(got, " ") {
		t.Errorf("malformed id should be replaced, got %q", got)
	}
}

func TestClientCannotSpoofForwardedFor(t *testing.T) {
	g := New(testConfig(upstream(t, "api"), upstream(t, "web")))
	_, body := send(g, "GET", "/api/x", "192.0.2.1:1111", nil, map[string]string{"X-Forwarded-For": "10.9.9.9"})
	if body["xff"] != "192.0.2.1" {
		t.Errorf("upstream should only see the real client IP, got %q", body["xff"])
	}

	// A spoofed header must not let a client escape its own rate limit either.
	cfg := testConfig(upstream(t, "api"), upstream(t, "web"))
	g = New(cfg)
	for i := range cfg.AuthBurst + 1 {
		res, _ := send(g, "POST", "/api/v1/auth/login", "192.0.2.1:1111", nil,
			map[string]string{"X-Forwarded-For": "10.0.0." + string(rune('0'+i))})
		if i == cfg.AuthBurst && res.StatusCode != http.StatusTooManyRequests {
			t.Fatalf("spoofed X-Forwarded-For bypassed the limit: status %d", res.StatusCode)
		}
	}
}

func TestTrustedForwardedFor(t *testing.T) {
	cfg := testConfig(upstream(t, "api"), upstream(t, "web"))
	cfg.TrustForwardedFor = true
	g := New(cfg)
	// The load balancer appends the real client IP as the last entry.
	_, body := send(g, "GET", "/api/x", "10.0.0.2:1111", nil, map[string]string{"X-Forwarded-For": "6.6.6.6, 203.0.113.7"})
	if body["xff"] != "203.0.113.7" {
		t.Errorf("want the load balancer's entry, got %q", body["xff"])
	}
}

func TestAuthRateLimit(t *testing.T) {
	cfg := testConfig(upstream(t, "api"), upstream(t, "web"))
	g := New(cfg)

	for i := range cfg.AuthBurst {
		if res, _ := send(g, "POST", "/api/v1/auth/login", "192.0.2.1:1111", nil, nil); res.StatusCode != 200 {
			t.Fatalf("attempt %d: status %d", i+1, res.StatusCode)
		}
	}
	res, body := send(g, "POST", "/api/v1/auth/register", "192.0.2.1:1111", nil, nil)
	if res.StatusCode != http.StatusTooManyRequests || body == nil {
		t.Fatalf("want 429 after %d attempts, got %d", cfg.AuthBurst, res.StatusCode)
	}
	if ra := res.Header.Get("Retry-After"); ra != "12" {
		t.Errorf("Retry-After: got %q, want 12 (one attempt per 12s at 5/min)", ra)
	}

	// Other endpoints and other clients are unaffected.
	if res, _ := send(g, "GET", "/api/v1/listings", "192.0.2.1:1111", nil, nil); res.StatusCode != 200 {
		t.Errorf("reads should not hit the login limit: %d", res.StatusCode)
	}
	if res, _ := send(g, "POST", "/api/v1/auth/login", "192.0.2.2:2222", nil, nil); res.StatusCode != 200 {
		t.Errorf("another IP should not be limited: %d", res.StatusCode)
	}
}

func TestAPIRateLimit(t *testing.T) {
	cfg := testConfig(upstream(t, "api"), upstream(t, "web"))
	cfg.APIRatePerSecond, cfg.APIBurst = 1, 3
	g := New(cfg)
	codes := []int{}
	for range 4 {
		res, _ := send(g, "GET", "/api/v1/listings", "192.0.2.1:1111", nil, nil)
		codes = append(codes, res.StatusCode)
	}
	if codes[2] != 200 || codes[3] != http.StatusTooManyRequests {
		t.Fatalf("want 3 allowed then 429, got %v", codes)
	}
	if res, _ := send(g, "GET", "/listings", "192.0.2.1:1111", nil, nil); res.StatusCode != 200 {
		t.Errorf("pages are not rate limited, got %d", res.StatusCode)
	}
}

func TestBodySizeLimit(t *testing.T) {
	g := New(testConfig(upstream(t, "api"), upstream(t, "web")))
	big := strings.Repeat("x", 2048)

	res, body := send(g, "POST", "/api/v1/listings", "192.0.2.1:1111", strings.NewReader(big), nil)
	if res.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("with Content-Length: want 413, got %d %v", res.StatusCode, body)
	}

	// Without Content-Length (chunked), the limit applies while streaming.
	req := httptest.NewRequest("POST", "/api/v1/listings", io.NopCloser(strings.NewReader(big)))
	req.ContentLength = -1
	req.RemoteAddr = "192.0.2.1:1111"
	rec := httptest.NewRecorder()
	g.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("chunked: want 413, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestUpstreamDown(t *testing.T) {
	dead, _ := url.Parse("http://127.0.0.1:1") // nothing listens on port 1
	g := New(testConfig(dead, dead))

	res, body := send(g, "GET", "/api/v1/listings", "192.0.2.1:1111", nil, nil)
	if res.StatusCode != http.StatusBadGateway {
		t.Fatalf("want 502, got %d", res.StatusCode)
	}
	if !strings.Contains(res.Header.Get("Content-Type"), "application/json") || body == nil {
		t.Errorf("API errors should be JSON, got %q", res.Header.Get("Content-Type"))
	}
	if res, _ := send(g, "GET", "/", "192.0.2.1:1111", nil, nil); res.StatusCode != http.StatusBadGateway {
		t.Errorf("web: want 502, got %d", res.StatusCode)
	}
}

// Next.js dev mode reloads pages over a WebSocket; the gateway must pass upgrades through.
func TestWebSocketUpgradePassesThrough(t *testing.T) {
	echo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, buf, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Errorf("upstream hijack: %v", err)
			return
		}
		defer conn.Close()
		_, _ = buf.WriteString("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n")
		_ = buf.Flush()
		line, _ := buf.ReadString('\n')
		_, _ = buf.WriteString("echo:" + line)
		_ = buf.Flush()
	}))
	defer echo.Close()
	webURL, _ := url.Parse(echo.URL)

	gw := httptest.NewServer(New(testConfig(upstream(t, "api"), webURL)))
	defer gw.Close()

	conn, err := net.Dial("tcp", strings.TrimPrefix(gw.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	_, _ = io.WriteString(conn, "GET /_next/webpack-hmr HTTP/1.1\r\nHost: localhost\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n")

	r := bufio.NewReader(conn)
	res, err := http.ReadResponse(r, nil)
	if err != nil || res.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("want 101, got %v, %v", res, err)
	}
	_, _ = io.WriteString(conn, "ping\n")
	if line, _ := r.ReadString('\n'); line != "echo:ping\n" {
		t.Fatalf("frames not relayed, got %q", line)
	}
}

func TestLimiterSweep(t *testing.T) {
	l := newKeyedLimiter(1, 1)
	now := time.Now()
	l.reserve("old", now.Add(-time.Hour))
	l.reserve("new", now)
	l.sweep(now, 10*time.Minute)
	if l.size() != 1 {
		t.Fatalf("idle entry should be removed, %d left", l.size())
	}
}
