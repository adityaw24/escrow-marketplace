package server_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"escrow-marketplace/api/internal/chat"
	"escrow-marketplace/api/internal/config"
	"escrow-marketplace/api/internal/server"
)

type chatEvent struct {
	Type    string       `json:"type"`
	Message chat.Message `json:"message"`
}

// chatServer runs a router with a live hub behind a real HTTP server, with
// timeouts far shorter than a chat session, like production's.
func chatServer(t *testing.T, cfg config.Config) *httptest.Server {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	hub := chat.NewHub(pool)
	go hub.Run(ctx)
	select {
	case <-hub.Ready():
	case <-time.After(5 * time.Second):
		t.Fatal("hub did not start listening")
	}
	cfg.AppEnv = "development"
	cfg.JWTSecret = "integration-test-secret-at-least-32-chars"
	cfg.JWTTTL = time.Hour
	cfg.CORSOrigins = []string{webOrigin}
	srv := httptest.NewUnstartedServer(server.NewRouter(cfg, pool, server.WithChatHub(hub)))
	srv.Config.ReadTimeout = 300 * time.Millisecond
	srv.Config.WriteTimeout = 300 * time.Millisecond
	srv.Start()
	t.Cleanup(srv.Close)
	return srv
}

func dialChat(t *testing.T, srv *httptest.Server, c client, orderID, after, origin string) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	h := http.Header{"Origin": {origin}}
	if c.cookie != nil {
		h.Set("Cookie", c.cookie.String())
	}
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/v1/orders/" + orderID + "/messages/ws?after=" + after
	return websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: h})
}

func readEvent(t *testing.T, conn *websocket.Conn) chatEvent {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var e chatEvent
	if err := wsjson.Read(ctx, conn, &e); err != nil {
		t.Fatalf("reading chat event: %v", err)
	}
	return e
}

func sendMessage(t *testing.T, c client, orderID, body string, want int) {
	t.Helper()
	code, resp := c.do("POST", "/api/v1/orders/"+orderID+"/messages", map[string]any{"body": body})
	expect(t, "send "+body, code, want, resp)
}

func TestChatStreamsMessagesFromAnyInstance(t *testing.T) {
	fresh(t)
	srv := chatServer(t, config.Config{})
	seller := signUp(t, "seller@test.dev", "seller")
	buyer := signUp(t, "buyer@test.dev", "buyer")
	outsider := signUp(t, "outsider@test.dev", "buyer")
	orderID := placeOrder(t, buyer, createListing(t, seller, 300000))

	sendMessage(t, buyer, orderID, "Hi, can you use green?", http.StatusCreated)

	conn, _, err := dialChat(t, srv, seller, orderID, "0", webOrigin)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	first := readEvent(t, conn)
	if first.Type != "message" || first.Message.Body != "Hi, can you use green?" || first.Message.SenderName != "Test buyer" {
		t.Fatalf("backlog: %+v", first)
	}

	// Past the server's read and write timeouts, the socket still works.
	time.Sleep(time.Second)
	// Sent through the package router, which has no hub: like another API
	// instance. The message arrives through Postgres NOTIFY.
	sendMessage(t, seller, orderID, "Sure, green it is.", http.StatusCreated)
	second := readEvent(t, conn)
	if second.Message.Body != "Sure, green it is." || second.Message.ID <= first.Message.ID {
		t.Fatalf("live: %+v", second)
	}

	// Reconnecting with after= only sends what was missed.
	again, _, err := dialChat(t, srv, buyer, orderID, strconv.FormatInt(first.Message.ID, 10), webOrigin)
	if err != nil {
		t.Fatal(err)
	}
	defer again.CloseNow()
	if e := readEvent(t, again); e.Message.ID != second.Message.ID {
		t.Fatalf("after reconnect: %+v", e)
	}

	code, body := buyer.do("GET", "/api/v1/orders/"+orderID+"/messages", nil)
	expect(t, "list", code, http.StatusOK, body)
	if n := len(body["items"].([]any)); n != 2 {
		t.Fatalf("listed %d messages, want 2", n)
	}

	// Outsiders see nothing.
	if _, res, err := dialChat(t, srv, outsider, orderID, "0", webOrigin); err == nil || res == nil || res.StatusCode != http.StatusNotFound {
		t.Fatalf("outsider stream: %v %v", res, err)
	}
	sendMessage(t, outsider, orderID, "hello", http.StatusNotFound)
	code, body = outsider.do("GET", "/api/v1/orders/"+orderID+"/messages", nil)
	expect(t, "outsider list", code, http.StatusNotFound, body)
	if _, res, err := dialChat(t, srv, client{t: t}, orderID, "0", webOrigin); err == nil || res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous stream: %v %v", res, err)
	}
}

func TestChatRefusesOtherOrigins(t *testing.T) {
	fresh(t)
	srv := chatServer(t, config.Config{})
	seller := signUp(t, "seller@test.dev", "seller")
	buyer := signUp(t, "buyer@test.dev", "buyer")
	orderID := placeOrder(t, buyer, createListing(t, seller, 300000))

	// A page on another site opening a socket with the buyer's cookie.
	_, res, err := dialChat(t, srv, buyer, orderID, "0", "https://evil.example")
	if err == nil || res == nil || res.StatusCode != http.StatusForbidden {
		t.Fatalf("foreign origin: %v %v", res, err)
	}
}

func TestChatRules(t *testing.T) {
	fresh(t)
	seller := signUp(t, "seller@test.dev", "seller")
	buyer := signUp(t, "buyer@test.dev", "buyer")
	listingID := createListing(t, seller, 300000)
	orderID := placeOrder(t, buyer, listingID)

	sendMessage(t, buyer, orderID, "   ", http.StatusUnprocessableEntity)
	sendMessage(t, buyer, orderID, strings.Repeat("a", 2001), http.StatusUnprocessableEntity)
	sendMessage(t, buyer, orderID, strings.Repeat("é", 2000), http.StatusCreated) // characters, not bytes

	cancelled := placeOrder(t, buyer, listingID)
	code, body := act(buyer, cancelled, "cancel", "")
	expect(t, "cancel", code, http.StatusOK, body)
	sendMessage(t, buyer, cancelled, "still there?", http.StatusConflict)

	// A per-user limit on messages.
	limited := server.NewRouter(config.Config{
		AppEnv: "development", JWTSecret: "integration-test-secret-at-least-32-chars", JWTTTL: time.Hour,
		CORSOrigins: []string{webOrigin}, ChatMessagesPerMinute: 60, ChatBurst: 2,
	}, pool)
	codes := []int{}
	for range 3 {
		rec := raw(t, limited, "POST", "/api/v1/orders/"+orderID+"/messages", `{"body":"spam"}`,
			map[string]string{"Cookie": buyer.cookie.String()})
		codes = append(codes, rec.Code)
	}
	if codes[0] != 201 || codes[1] != 201 || codes[2] != 429 {
		t.Fatalf("rate limit codes %v", codes)
	}
}
