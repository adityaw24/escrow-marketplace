package whatsapp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNormalize(t *testing.T) {
	ok := map[string]string{
		"0812-3456-7890":    "+6281234567890",
		"0812 3456 7890":    "+6281234567890",
		"+62 812 3456 7890": "+6281234567890",
		"6281234567890":     "+6281234567890",
		"81234567890":       "+6281234567890",
		"(0812) 3456.7890":  "+6281234567890",
		"+1 415 555 0100":   "+14155550100",
		"0065 9123 4567":    "+6591234567",
	}
	for in, want := range ok {
		if got, err := Normalize(in); err != nil || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "12", "abc", "+0123456789", "0812345678901234567", "+62812\n3456"} {
		if got, err := Normalize(in); err == nil {
			t.Errorf("Normalize(%q) = %q, want an error", in, got)
		}
	}
}

func TestMask(t *testing.T) {
	if got := Mask("+6281234567890"); got != "+62 812-****-7890" {
		t.Errorf("Mask = %q", got)
	}
	if got := Mask("+14155550100"); got != "+141****0100" {
		t.Errorf("Mask = %q", got)
	}
}

func TestCloudSendsAuthenticationTemplate(t *testing.T) {
	var got map[string]any
	var auth, path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth, path = r.Header.Get("Authorization"), r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.Write([]byte(`{"messages":[{"id":"wamid.x"}]}`))
	}))
	defer srv.Close()

	c := NewCloud(CloudConfig{BaseURL: srv.URL + "/v23.0/", AccessToken: "tok", PhoneNumberID: "123",
		Template: "verify_code", Language: "en_US"})
	if err := c.SendCode(context.Background(), "+6281234567890", "482913"); err != nil {
		t.Fatal(err)
	}
	if path != "/v23.0/123/messages" || auth != "Bearer tok" {
		t.Fatalf("path %q auth %q", path, auth)
	}
	b, _ := json.Marshal(got)
	for _, want := range []string{`"to":"6281234567890"`, `"name":"verify_code"`, `"code":"en_US"`,
		`"sub_type":"url"`, `"text":"482913"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("request lacks %s: %s", want, b)
		}
	}
}

func TestCloudReportsAPIErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error":{"message":"Recipient phone number not in allowed list","code":131030}}`))
	}))
	defer srv.Close()
	c := NewCloud(CloudConfig{BaseURL: srv.URL, AccessToken: "tok", PhoneNumberID: "123", Template: "t", Language: "en_US"})
	err := c.SendCode(context.Background(), "+6281234567890", "000000")
	if err == nil || !strings.Contains(err.Error(), "131030") {
		t.Fatalf("err = %v", err)
	}
}
