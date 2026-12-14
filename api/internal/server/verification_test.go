package server_test

import (
	"context"
	"net/http"
	"regexp"
	"sync"
	"testing"
	"time"

	"escrow-marketplace/api/internal/mail"
)

// fakeMailer keeps every message instead of sending it.
type fakeMailer struct {
	mu   sync.Mutex
	sent []mail.Message
}

func (f *fakeMailer) Send(_ context.Context, m mail.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, m)
	return nil
}

// to returns the messages sent to addr.
func (f *fakeMailer) to(addr string) []mail.Message {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []mail.Message
	for _, m := range f.sent {
		if m.To == addr {
			out = append(out, m)
		}
	}
	return out
}

var linkToken = regexp.MustCompile(`/verify-email\?token=([A-Za-z0-9_-]+)`)

// lastToken is the token in the newest link sent to addr.
func lastToken(t *testing.T, addr string) string {
	t.Helper()
	msgs := mailbox.to(addr)
	if len(msgs) == 0 {
		t.Fatalf("no email sent to %s", addr)
	}
	m := linkToken.FindStringSubmatch(msgs[len(msgs)-1].Text)
	if m == nil {
		t.Fatalf("no verification link in email to %s: %q", addr, msgs[len(msgs)-1].Text)
	}
	return m[1]
}

func register(t *testing.T, email string) {
	t.Helper()
	code, body := client{t: t}.do("POST", "/api/v1/auth/register",
		map[string]any{"email": email, "name": "Nina", "password": "password123", "role": "buyer"})
	expect(t, "register", code, http.StatusCreated, body)
}

func TestEmailVerificationFlow(t *testing.T) {
	fresh(t)
	anon := client{t: t}
	const email = "nina@test.dev"
	register(t, email)

	msgs := mailbox.to(email)
	if len(msgs) != 1 || msgs[0].Subject == "" || msgs[0].HTML == "" {
		t.Fatalf("want one verification email, got %+v", msgs)
	}
	token := lastToken(t, email)

	// Unverified: the right password is refused with a distinct code, a wrong
	// one still looks like any failed login.
	code, body := anon.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": "password123"})
	expect(t, "login before verifying", code, http.StatusForbidden, body)
	if errCode := body["error"].(map[string]any)["code"]; errCode != "account_not_verified" {
		t.Fatalf("error code %v", errCode)
	}
	code, body = anon.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": "wrong-password"})
	expect(t, "wrong password before verifying", code, http.StatusUnauthorized, body)

	code, body = anon.do("POST", "/api/v1/auth/verify-email", map[string]any{"token": "not-a-real-token"})
	expect(t, "unknown token", code, http.StatusBadRequest, body)

	// Verifying logs the user in.
	rec := raw(t, router, "POST", "/api/v1/auth/verify-email", `{"token":"`+token+`"}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("verify: %d %s", rec.Code, rec.Body)
	}
	var session *http.Cookie
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == "access_token" && ck.Value != "" {
			session = ck
		}
	}
	if session == nil {
		t.Fatal("verify set no session cookie")
	}
	code, body = client{t: t, cookie: session}.do("GET", "/api/v1/me", nil)
	expect(t, "me after verifying", code, http.StatusOK, body)

	// A link works once.
	code, body = anon.do("POST", "/api/v1/auth/verify-email", map[string]any{"token": token})
	expect(t, "reused token", code, http.StatusBadRequest, body)

	code, body = anon.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": "password123"})
	expect(t, "login after verifying", code, http.StatusOK, body)

	// Verified accounts are not sent another link.
	code, body = anon.do("POST", "/api/v1/auth/resend-verification", map[string]any{"email": email})
	expect(t, "resend when verified", code, http.StatusAccepted, body)
	if n := len(mailbox.to(email)); n != 1 {
		t.Fatalf("verified account got %d emails, want 1", n)
	}
}

func TestResendVerification(t *testing.T) {
	fresh(t)
	anon := client{t: t}
	const email = "late@test.dev"
	register(t, email)
	first := lastToken(t, email)

	// Too soon after the first link: accepted, but nothing is sent.
	code, body := anon.do("POST", "/api/v1/auth/resend-verification", map[string]any{"email": email})
	expect(t, "resend too soon", code, http.StatusAccepted, body)
	if n := len(mailbox.to(email)); n != 1 {
		t.Fatalf("resend within a minute sent email: %d messages", n)
	}

	// Unknown addresses get the same answer and no email.
	code, body = anon.do("POST", "/api/v1/auth/resend-verification", map[string]any{"email": "ghost@test.dev"})
	expect(t, "resend unknown", code, http.StatusAccepted, body)
	if n := len(mailbox.to("ghost@test.dev")); n != 0 {
		t.Fatalf("unknown address got %d emails", n)
	}

	// After the gap, a new link replaces the old one.
	if _, err := pool.Exec(context.Background(),
		`UPDATE email_verification_tokens SET created_at = now() - interval '2 minutes'`); err != nil {
		t.Fatal(err)
	}
	code, body = anon.do("POST", "/api/v1/auth/resend-verification", map[string]any{"email": "LATE@test.dev"})
	expect(t, "resend", code, http.StatusAccepted, body)
	second := lastToken(t, email)
	if second == first {
		t.Fatal("resend reused the old token")
	}
	code, body = anon.do("POST", "/api/v1/auth/verify-email", map[string]any{"token": first})
	expect(t, "replaced token", code, http.StatusBadRequest, body)
	code, body = anon.do("POST", "/api/v1/auth/verify-email", map[string]any{"token": second})
	expect(t, "new token", code, http.StatusOK, body)
}

func TestExpiredVerificationLink(t *testing.T) {
	fresh(t)
	const email = "slow@test.dev"
	register(t, email)
	token := lastToken(t, email)
	if _, err := pool.Exec(context.Background(),
		`UPDATE email_verification_tokens SET expires_at = $1`, time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	code, body := client{t: t}.do("POST", "/api/v1/auth/verify-email", map[string]any{"token": token})
	expect(t, "expired token", code, http.StatusBadRequest, body)
}
