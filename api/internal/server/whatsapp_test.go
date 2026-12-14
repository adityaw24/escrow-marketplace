package server_test

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"escrow-marketplace/api/internal/config"
	"escrow-marketplace/api/internal/server"
)

// fakeWhatsApp keeps every code instead of sending it.
type fakeWhatsApp struct {
	mu    sync.Mutex
	codes map[string][]string
}

func (f *fakeWhatsApp) SendCode(_ context.Context, phone, code string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.codes == nil {
		f.codes = map[string][]string{}
	}
	f.codes[phone] = append(f.codes[phone], code)
	return nil
}

func (f *fakeWhatsApp) sent(phone string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.codes[phone]...)
}

func (f *fakeWhatsApp) last(t *testing.T, phone string) string {
	t.Helper()
	codes := f.sent(phone)
	if len(codes) == 0 {
		t.Fatalf("no WhatsApp code sent to %s", phone)
	}
	return codes[len(codes)-1]
}

func registerWithPhone(t *testing.T, email, phone, via string) (int, map[string]any) {
	t.Helper()
	return client{t: t}.do("POST", "/api/v1/auth/register", map[string]any{
		"email": email, "name": "Wati", "password": "password123", "role": "seller",
		"phone": phone, "verify_via": via,
	})
}

// wrongCode is a valid-looking code that differs from code.
func wrongCode(code string) string {
	if code == "000000" {
		return "111111"
	}
	return "000000"
}

func TestWhatsAppVerificationFlow(t *testing.T) {
	fresh(t)
	anon := client{t: t}
	const email, phone = "wati@test.dev", "+6281234567890"

	code, body := registerWithPhone(t, email, "0812-3456-7890", "whatsapp")
	expect(t, "register", code, http.StatusCreated, body)
	if body["verify_via"] != "whatsapp" || body["user"].(map[string]any)["phone"] != phone {
		t.Fatalf("register body %v", body)
	}
	if n := len(mailbox.to(email)); n != 0 {
		t.Fatalf("WhatsApp signup also sent %d emails", n)
	}
	otp := phoneBox.last(t, phone)

	// Login explains how to verify, with the number masked.
	code, body = anon.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": "password123"})
	expect(t, "login before verifying", code, http.StatusForbidden, body)
	details := body["error"].(map[string]any)["details"].(map[string]any)
	if details["whatsapp"] != "+62 812-****-7890" || details["whatsapp_enabled"] != true {
		t.Fatalf("details %v", details)
	}

	code, body = anon.do("POST", "/api/v1/auth/whatsapp/verify", map[string]any{"email": email, "code": wrongCode(otp)})
	expect(t, "wrong code", code, http.StatusBadRequest, body)
	code, body = anon.do("POST", "/api/v1/auth/whatsapp/verify", map[string]any{"email": email, "code": "12ab56"})
	expect(t, "non-numeric code", code, http.StatusBadRequest, body)

	rec := raw(t, router, "POST", "/api/v1/auth/whatsapp/verify", `{"email":"`+email+`","code":"`+otp+`"}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("verify: %d %s", rec.Code, rec.Body)
	}
	if len(rec.Result().Cookies()) == 0 {
		t.Fatal("verify set no session cookie")
	}

	// A code works once, and the account now logs in.
	code, body = anon.do("POST", "/api/v1/auth/whatsapp/verify", map[string]any{"email": email, "code": otp})
	expect(t, "reused code", code, http.StatusBadRequest, body)
	code, body = anon.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": "password123"})
	expect(t, "login after verifying", code, http.StatusOK, body)
	if u := body["user"].(map[string]any); u["phone_verified"] != true || u["email_verified"] != false {
		t.Fatalf("user %v", u)
	}

	// A verified number cannot be verified again on another account.
	code, body = registerWithPhone(t, "copycat@test.dev", "+62 812 3456 7890", "whatsapp")
	expect(t, "register with a taken number", code, http.StatusCreated, body)
	code, body = anon.do("POST", "/api/v1/auth/whatsapp/verify",
		map[string]any{"email": "copycat@test.dev", "code": phoneBox.last(t, phone)})
	expect(t, "verify a taken number", code, http.StatusConflict, body)
}

func TestWhatsAppCodeLimits(t *testing.T) {
	fresh(t)
	anon := client{t: t}
	const email, phone = "guess@test.dev", "+6285700001111"
	code, body := registerWithPhone(t, email, "085700001111", "whatsapp")
	expect(t, "register", code, http.StatusCreated, body)
	otp := phoneBox.last(t, phone)

	// Five wrong guesses use up the code: even the right one fails after.
	for i := range 5 {
		code, body = anon.do("POST", "/api/v1/auth/whatsapp/verify", map[string]any{"email": email, "code": wrongCode(otp)})
		expect(t, "wrong guess", code, http.StatusBadRequest, body)
		if want := "invalid_code"; body["error"].(map[string]any)["code"] != want {
			t.Fatalf("guess %d: %v", i, body)
		}
	}
	code, body = anon.do("POST", "/api/v1/auth/whatsapp/verify", map[string]any{"email": email, "code": otp})
	expect(t, "right code after five wrong", code, http.StatusBadRequest, body)
	if body["error"].(map[string]any)["code"] != "code_expired" {
		t.Fatalf("body %v", body)
	}

	// A new code is refused within a minute, and silently for unknown emails.
	code, body = anon.do("POST", "/api/v1/auth/whatsapp/send-code", map[string]any{"email": email})
	expect(t, "send too soon", code, http.StatusAccepted, body)
	code, body = anon.do("POST", "/api/v1/auth/whatsapp/send-code", map[string]any{"email": "nobody@test.dev"})
	expect(t, "send to unknown", code, http.StatusAccepted, body)
	if n := len(phoneBox.sent(phone)); n != 1 {
		t.Fatalf("%d codes sent, want 1", n)
	}

	if _, err := pool.Exec(context.Background(),
		`UPDATE phone_verification_codes SET created_at = now() - interval '2 minutes'`); err != nil {
		t.Fatal(err)
	}
	code, body = anon.do("POST", "/api/v1/auth/whatsapp/send-code", map[string]any{"email": email})
	expect(t, "send again", code, http.StatusAccepted, body)
	fresh := phoneBox.last(t, phone)
	code, body = anon.do("POST", "/api/v1/auth/whatsapp/verify", map[string]any{"email": email, "code": fresh})
	expect(t, "new code", code, http.StatusOK, body)

	// Expired codes fail.
	const other, otherPhone = "late2@test.dev", "+6285700002222"
	registerWithPhone(t, other, otherPhone, "whatsapp")
	if _, err := pool.Exec(context.Background(),
		`UPDATE phone_verification_codes SET expires_at = $1`, time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	code, body = anon.do("POST", "/api/v1/auth/whatsapp/verify",
		map[string]any{"email": other, "code": phoneBox.last(t, otherPhone)})
	expect(t, "expired code", code, http.StatusBadRequest, body)
}

func TestRegisterPhoneChoices(t *testing.T) {
	fresh(t)
	cases := []struct {
		name, email, phone, via string
		status                  int
		field                   string
	}{
		{"whatsapp without a number", "a@test.dev", "", "whatsapp", http.StatusBadRequest, "phone"},
		{"invalid number", "b@test.dev", "12345", "email", http.StatusBadRequest, "phone"},
		{"unknown channel", "c@test.dev", "", "sms", http.StatusBadRequest, "verify_via"},
		{"number but email chosen", "d@test.dev", "081311112222", "email", http.StatusCreated, ""},
		{"no number, default channel", "e@test.dev", "", "", http.StatusCreated, ""},
	}
	for _, tc := range cases {
		code, body := registerWithPhone(t, tc.email, tc.phone, tc.via)
		expect(t, tc.name, code, tc.status, body)
		if tc.field != "" {
			if _, ok := body["error"].(map[string]any)["fields"].(map[string]any)[tc.field]; !ok {
				t.Errorf("%s: no message for %s: %v", tc.name, tc.field, body)
			}
		}
	}
	if len(mailbox.to("d@test.dev")) != 1 || len(phoneBox.sent("+6281311112222")) != 0 {
		t.Fatal("choosing email with a number should send only an email")
	}

	// Without a WhatsApp sender outside development, only email is offered.
	noWA := server.NewRouter(config.Config{
		AppEnv: "staging", JWTSecret: "integration-test-secret-at-least-32-chars", JWTTTL: time.Hour,
		CORSOrigins: []string{webOrigin},
	}, pool, server.WithMailer(mailbox))
	rec := raw(t, noWA, "GET", "/api/v1/auth/verification-methods", "", nil)
	if rec.Code != http.StatusOK || rec.Body.String() != `{"email":true,"whatsapp":false}` {
		t.Fatalf("methods: %d %s", rec.Code, rec.Body)
	}
	rec = raw(t, noWA, "POST", "/api/v1/auth/register",
		`{"email":"f@test.dev","name":"Fia","password":"password123","role":"buyer","phone":"081300000000","verify_via":"whatsapp"}`, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("whatsapp without a sender: %d %s", rec.Code, rec.Body)
	}
}
