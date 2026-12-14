package mail

import (
	"bytes"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"testing"
)

func TestBuildMultipart(t *testing.T) {
	from := &mail.Address{Name: "Escrow Marketplace", Address: "noreply@example.com"}
	to := &mail.Address{Address: "budi@example.com"}
	raw, err := build(from, to, Message{
		Subject: "Verifikasi email — Escrow",
		Text:    "Open https://example.com/verify-email?token=abc\nThanks",
		HTML:    `<p><a href="https://example.com/verify-email?token=abc">Verify</a></p>`,
	})
	if err != nil {
		t.Fatal(err)
	}
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if got := msg.Header.Get("To"); got != "<budi@example.com>" {
		t.Errorf("To = %q", got)
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	if err != nil || subject != "Verifikasi email — Escrow" {
		t.Errorf("Subject = %q (%v)", subject, err)
	}
	mediaType, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/alternative" {
		t.Fatalf("Content-Type %q: %v", mediaType, err)
	}
	parts := multipart.NewReader(msg.Body, params["boundary"])
	var bodies []string
	for {
		p, err := parts.NextRawPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(quotedprintable.NewReader(p))
		if err != nil {
			t.Fatal(err)
		}
		bodies = append(bodies, p.Header.Get("Content-Type")+"|"+string(b))
	}
	if len(bodies) != 2 || !strings.HasPrefix(bodies[0], "text/plain") || !strings.HasPrefix(bodies[1], "text/html") {
		t.Fatalf("parts = %q", bodies)
	}
	if !strings.Contains(bodies[0], "verify-email?token=abc\r\nThanks") {
		t.Errorf("text part = %q", bodies[0])
	}
}

func TestBuildRejectsHeaderInjection(t *testing.T) {
	from := &mail.Address{Address: "noreply@example.com"}
	to := &mail.Address{Address: "budi@example.com"}
	if _, err := build(from, to, Message{Subject: "Hi\r\nBcc: victim@example.com", Text: "x"}); err == nil {
		t.Fatal("subject with a line break was accepted")
	}
}

func TestNewSMTPValidatesFrom(t *testing.T) {
	if _, err := NewSMTP(SMTPConfig{Host: "smtp.gmail.com", Port: 587, From: "not an address"}); err == nil {
		t.Fatal("invalid From accepted")
	}
	if _, err := NewSMTP(SMTPConfig{Host: "smtp.gmail.com", Port: 587, From: "Shop <shop@gmail.com>"}); err != nil {
		t.Fatal(err)
	}
}
