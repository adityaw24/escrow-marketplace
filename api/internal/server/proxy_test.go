package server_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"escrow-marketplace/api/internal/config"
	"escrow-marketplace/api/internal/server"
)

// The API behind the web app's address on Vercel, with its own address closed.
func TestProxyRequired(t *testing.T) {
	fresh(t)
	secret := strings.Repeat("s", 32)
	h := server.NewRouter(config.Config{
		AppEnv: "development", JWTSecret: "integration-test-secret-at-least-32-chars", JWTTTL: time.Hour,
		CORSOrigins: []string{webOrigin}, ClientIPHeader: "X-Real-IP", AuthRatePerMinute: 1, AuthBurst: 1,
		ProxySecret: secret, ProxyRequired: true,
	}, pool)
	for _, tc := range []struct {
		name, path string
		headers    map[string]string
		want       int
	}{
		{"direct", "/api/v1/listings", nil, 403},
		{"wrong secret", "/api/v1/listings", map[string]string{"X-Proxy-Secret": "x" + secret[1:]}, 403},
		{"through Vercel", "/api/v1/listings", map[string]string{"X-Proxy-Secret": secret}, 200},
		{"health check", "/healthz", nil, 200},
		{"socket without a ticket", "/api/v1/orders/x/messages/ws", nil, 401},
		{"messages", "/api/v1/orders/x/messages", nil, 403},
	} {
		if rec := raw(t, h, "GET", tc.path, "", tc.headers); rec.Code != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, rec.Code, tc.want)
		}
	}

	// Limits count visitors by Vercel's header, not by Vercel's own address or a made-up one.
	login := func(ip, realIP string) int {
		return raw(t, h, "POST", "/api/v1/auth/login", `{"email":"a@test.dev","password":"wrong-password"}`,
			map[string]string{"X-Proxy-Secret": secret, "X-Vercel-Forwarded-For": ip, "X-Real-IP": realIP}).Code
	}
	if a, b, c := login("203.0.113.1", "1.1.1.1"), login("203.0.113.1", "1.1.1.2"), login("203.0.113.2", "1.1.1.1"); a != 401 || b != 429 || c != 401 {
		t.Errorf("logins: %d %d %d, want 401 429 401", a, b, c)
	}
}

func TestChatTicket(t *testing.T) {
	fresh(t)
	srv := chatServer(t, config.Config{})
	seller := signUp(t, "seller@test.dev", "seller")
	buyer := signUp(t, "buyer@test.dev", "buyer")
	outsider := signUp(t, "outsider@test.dev", "buyer")
	listing := createListing(t, seller, 300000)
	orderID, other := placeOrder(t, buyer, listing), placeOrder(t, buyer, listing)
	sendMessage(t, buyer, orderID, "Hello", http.StatusCreated)

	code, body := outsider.do("POST", "/api/v1/orders/"+orderID+"/messages/ticket", nil)
	expect(t, "outsider ticket", code, http.StatusNotFound, body)
	code, body = buyer.do("POST", "/api/v1/orders/"+orderID+"/messages/ticket", nil)
	expect(t, "ticket", code, http.StatusOK, body)
	ticket := body["ticket"].(string)

	dial := func(order, ticket, origin string) (*websocket.Conn, *http.Response, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/api/v1/orders/"+order+"/messages/ws?ticket="+ticket,
			&websocket.DialOptions{HTTPHeader: http.Header{"Origin": {origin}}})
	}
	conn, _, err := dial(orderID, ticket, webOrigin)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	if e := readEvent(t, conn); e.Message.Body != "Hello" {
		t.Fatalf("event: %+v", e)
	}
	for name, tc := range map[string]struct {
		order, ticket, origin string
		want                  int
	}{
		"another order":     {other, ticket, webOrigin, 401},
		"made up":           {orderID, "x", webOrigin, 401},
		"session as ticket": {orderID, buyer.cookie.Value, webOrigin, 401},
		"another site":      {orderID, ticket, "https://evil.example", 403},
	} {
		if _, res, err := dial(tc.order, tc.ticket, tc.origin); err == nil || res == nil || res.StatusCode != tc.want {
			t.Errorf("%s: %v %v, want %d", name, res, err, tc.want)
		}
	}
	// A ticket from a leaked URL is not a session.
	if rec := raw(t, router, "GET", "/api/v1/me", "", map[string]string{"Cookie": "access_token=" + ticket}); rec.Code != 401 {
		t.Errorf("ticket as session: %d, want 401", rec.Code)
	}
}
