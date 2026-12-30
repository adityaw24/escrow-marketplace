package server_test

// Integration tests: they run the real router against a real Postgres.
// Run with `make test-integration`; without TEST_DATABASE_URL they are skipped.

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"escrow-marketplace/api/internal/config"
	"escrow-marketplace/api/internal/server"
)

var (
	router *gin.Engine
	pool   *pgxpool.Pool
	// mailbox receives the email the package router sends.
	mailbox = &fakeMailer{}
	// phoneBox receives the WhatsApp codes the package router sends.
	phoneBox = &fakeWhatsApp{}
)

// fresh empties every table so each test starts from a known state.
func fresh(t *testing.T) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		`TRUNCATE users, listings, orders, order_events, order_messages, payments, payment_events,
			payouts, payout_events, webhook_receipts, ledger_accounts, ledger_transactions, ledger_entries RESTART IDENTITY CASCADE`); err != nil {
		t.Fatal(err)
	}
}

func TestMain(m *testing.M) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		os.Exit(0) // skipped: unit tests still run elsewhere
	}
	if err := resetSchema(url); err != nil {
		panic(err)
	}
	var err error
	pool, err = pgxpool.New(context.Background(), url)
	if err != nil {
		panic(err)
	}
	gin.SetMode(gin.TestMode)
	router = server.NewRouter(config.Config{
		AppEnv:      "development", // enables simulated payments for order tests
		JWTSecret:   "integration-test-secret-at-least-32-chars",
		JWTTTL:      time.Hour,
		CORSOrigins: []string{"http://localhost:3001"},
	}, pool, server.WithMailer(mailbox), server.WithWhatsApp(phoneBox))
	code := m.Run()
	pool.Close()
	os.Exit(code)
}

func resetSchema(url string) error {
	sqlDB, err := sql.Open("pgx", url)
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	if _, err := sqlDB.Exec(`DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		return err
	}
	goose.SetLogger(goose.NopLogger())
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	return goose.Up(sqlDB, "../../migrations")
}

// client sends requests as one logged-in user (or anonymously if cookie is nil).
type client struct {
	t      *testing.T
	cookie *http.Cookie
}

func (c client) do(method, path string, body any) (int, map[string]any) {
	c.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func signUp(t *testing.T, email, role string) client {
	t.Helper()
	anon := client{t: t}
	creds := map[string]any{"email": email, "name": "Test " + role, "password": "password123", "role": role}
	if code, body := anon.do("POST", "/api/v1/auth/register", creds); code != http.StatusCreated {
		t.Fatalf("register %s: %d %v", email, code, body)
	}
	// Tests other than the verification ones start from a confirmed address.
	if _, err := pool.Exec(context.Background(),
		`UPDATE users SET email_verified_at = now() WHERE email = $1`, email); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/api/v1/auth/login",
		bytes.NewBufferString(`{"email":"`+email+`","password":"password123"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == "access_token" {
			return client{t: t, cookie: ck}
		}
	}
	t.Fatalf("login %s: no session cookie (status %d)", email, rec.Code)
	return client{}
}

func expect(t *testing.T, what string, got, want int, body map[string]any) {
	t.Helper()
	if got != want {
		t.Fatalf("%s: status %d, want %d (body %v)", what, got, want, body)
	}
}

func TestListingLifecycle(t *testing.T) {
	fresh(t)
	anon := client{t: t}
	buyer := signUp(t, "buyer@test.dev", "buyer")
	seller := signUp(t, "seller@test.dev", "seller")
	rival := signUp(t, "rival@test.dev", "seller")

	valid := map[string]any{
		"title":         "Logo design for your startup",
		"description":   "Three logo concepts, two rounds of revisions, and source files.",
		"category":      "design",
		"price":         750000,
		"delivery_days": 5,
	}

	code, body := buyer.do("POST", "/api/v1/listings", valid)
	expect(t, "buyer creates listing", code, http.StatusForbidden, body)

	code, body = anon.do("POST", "/api/v1/listings", valid)
	expect(t, "anonymous creates listing", code, http.StatusUnauthorized, body)

	code, body = seller.do("POST", "/api/v1/listings", map[string]any{"title": "Hi", "category": "food", "price": 5})
	expect(t, "invalid listing", code, http.StatusBadRequest, body)
	fields := body["error"].(map[string]any)["fields"].(map[string]any)
	for _, f := range []string{"title", "description", "category", "price", "delivery_days"} {
		if _, ok := fields[f]; !ok {
			t.Errorf("expected a validation message for %q, got %v", f, fields)
		}
	}

	code, body = seller.do("POST", "/api/v1/listings", valid)
	expect(t, "seller creates listing", code, http.StatusCreated, body)
	id := body["listing"].(map[string]any)["id"].(string)

	code, body = anon.do("GET", "/api/v1/listings/"+id, nil)
	expect(t, "public get", code, http.StatusOK, body)
	if body["listing"].(map[string]any)["seller_name"] != "Test seller" {
		t.Errorf("expected seller_name in public listing, got %v", body["listing"])
	}

	searches := map[string]float64{
		"/api/v1/listings?q=LOGO":                 1, // case-insensitive
		"/api/v1/listings?category=design":        1,
		"/api/v1/listings?category=writing":       0,
		"/api/v1/listings?q=%25":                  0, // a literal "%" must not match everything
		"/api/v1/listings?q=logo&category=design": 1,
	}
	for path, want := range searches {
		code, body = anon.do("GET", path, nil)
		expect(t, path, code, http.StatusOK, body)
		if body["total"] != want {
			t.Errorf("%s: total %v, want %v", path, body["total"], want)
		}
	}

	code, body = rival.do("PATCH", "/api/v1/listings/"+id, map[string]any{"price": 10000})
	expect(t, "other seller updates", code, http.StatusNotFound, body)
	code, body = rival.do("DELETE", "/api/v1/listings/"+id, nil)
	expect(t, "other seller archives", code, http.StatusNotFound, body)

	code, body = seller.do("PATCH", "/api/v1/listings/"+id, map[string]any{})
	expect(t, "empty update", code, http.StatusBadRequest, body)

	code, body = seller.do("PATCH", "/api/v1/listings/"+id, map[string]any{"price": 900000, "status": "paused"})
	expect(t, "owner pauses", code, http.StatusOK, body)
	if l := body["listing"].(map[string]any); l["price"] != float64(900000) || l["status"] != "paused" {
		t.Errorf("update not applied: %v", l)
	}

	code, body = anon.do("GET", "/api/v1/listings/"+id, nil)
	expect(t, "public get paused", code, http.StatusNotFound, body)
	code, body = anon.do("GET", "/api/v1/listings", nil)
	expect(t, "public search", code, http.StatusOK, body)
	if body["total"] != float64(0) {
		t.Errorf("paused listing should not be searchable, total %v", body["total"])
	}

	code, body = seller.do("GET", "/api/v1/me/listings", nil)
	expect(t, "seller lists own", code, http.StatusOK, body)
	if n := len(body["items"].([]any)); n != 1 {
		t.Errorf("seller should still see paused listing, got %d items", n)
	}

	code, body = seller.do("DELETE", "/api/v1/listings/"+id, nil)
	expect(t, "owner archives", code, http.StatusNoContent, body)
	code, body = seller.do("PATCH", "/api/v1/listings/"+id, map[string]any{"status": "active"})
	expect(t, "reactivate archived", code, http.StatusNotFound, body)
	code, body = seller.do("GET", "/api/v1/me/listings", nil)
	expect(t, "seller lists after archive", code, http.StatusOK, body)
	if n := len(body["items"].([]any)); n != 0 {
		t.Errorf("archived listing should be hidden, got %d items", n)
	}

	code, body = anon.do("GET", "/api/v1/listings/not-a-uuid", nil)
	expect(t, "malformed id", code, http.StatusNotFound, body)
}

func TestRegisterValidationMessages(t *testing.T) {
	fresh(t)
	code, body := client{t: t}.do("POST", "/api/v1/auth/register",
		map[string]any{"email": "nope", "name": "A", "password": "short", "role": "admin"})
	expect(t, "invalid register", code, http.StatusBadRequest, body)
	fields := body["error"].(map[string]any)["fields"].(map[string]any)
	want := map[string]string{
		"email":    "must be a valid email address",
		"name":     "must be at least 2 characters",
		"password": "must be at least 8 characters",
		"role":     "must be one of: buyer, seller",
	}
	for f, msg := range want {
		if fields[f] != msg {
			t.Errorf("%s: got %q, want %q", f, fields[f], msg)
		}
	}
}

// The full router applies the login limit before the handler runs.
func TestLoginIsRateLimited(t *testing.T) {
	fresh(t)
	limited := server.NewRouter(config.Config{
		JWTSecret:         "integration-test-secret-at-least-32-chars",
		JWTTTL:            time.Hour,
		CORSOrigins:       []string{"http://localhost:3001"},
		AuthRatePerMinute: 5,
		AuthBurst:         5,
	}, pool)

	codes := []int{}
	for range 6 {
		req := httptest.NewRequest("POST", "/api/v1/auth/login",
			bytes.NewBufferString(`{"email":"nobody@test.dev","password":"wrong-password"}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		limited.ServeHTTP(rec, req)
		codes = append(codes, rec.Code)
	}
	if codes[4] != http.StatusUnauthorized || codes[5] != http.StatusTooManyRequests {
		t.Fatalf("want five 401s then 429, got %v", codes)
	}
}
