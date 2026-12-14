// Package whatsapp sends one-time verification codes over WhatsApp.
package whatsapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// Sender delivers a verification code to a WhatsApp number in E.164 form.
type Sender interface {
	SendCode(ctx context.Context, phone, code string) error
}

// LogSender writes codes to the log instead of sending them. It is for local
// development without WhatsApp credentials.
type LogSender struct{}

func (LogSender) SendCode(_ context.Context, phone, code string) error {
	slog.Info("whatsapp code not sent (no WhatsApp configured)", "phone", phone, "code", code)
	return nil
}

var e164 = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

// ErrInvalidPhone means a number could not be read as a phone number.
var ErrInvalidPhone = errors.New("must be a valid WhatsApp number, such as 0812 3456 7890 or +62 812 3456 7890")

// Normalize turns a number as people type it into E.164. Indonesian local
// forms are accepted: 0812..., 812... and 62812... all become +62812....
func Normalize(raw string) (string, error) {
	s := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '-', '.', '(', ')':
			return -1
		}
		return r
	}, strings.TrimSpace(raw))
	switch {
	case strings.HasPrefix(s, "+"):
	case strings.HasPrefix(s, "00"):
		s = "+" + s[2:]
	case strings.HasPrefix(s, "0"):
		s = "+62" + s[1:]
	case strings.HasPrefix(s, "62"):
		s = "+" + s
	case strings.HasPrefix(s, "8"):
		s = "+62" + s
	}
	if !e164.MatchString(s) {
		return "", ErrInvalidPhone
	}
	return s, nil
}

// Mask hides the middle of a number: +6281234567890 becomes +62 812-****-7890.
func Mask(phone string) string {
	if len(phone) < 9 {
		return phone
	}
	if strings.HasPrefix(phone, "+62") {
		return "+62 " + phone[3:6] + "-****-" + phone[len(phone)-4:]
	}
	return phone[:4] + "****" + phone[len(phone)-4:]
}

// CloudConfig is a WhatsApp Business number on Meta's Cloud API.
type CloudConfig struct {
	// BaseURL is the Graph API with its version, such as https://graph.facebook.com/v23.0.
	BaseURL string
	// AccessToken is a system user token with whatsapp_business_messaging.
	AccessToken string
	// PhoneNumberID is the sending number's ID (not the number itself).
	PhoneNumberID string
	// Template is an approved template in the Authentication category with a
	// copy-code button, and Language its language code, such as en_US or id.
	Template string
	Language string
}

// Cloud sends codes through Meta's WhatsApp Cloud API, with an
// authentication template: Meta only lets businesses start a conversation
// with an approved template.
type Cloud struct {
	cfg  CloudConfig
	http *http.Client
}

func NewCloud(cfg CloudConfig) *Cloud {
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	return &Cloud{cfg: cfg, http: &http.Client{Timeout: 15 * time.Second}}
}

type textParam struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type component struct {
	Type       string      `json:"type"`
	SubType    string      `json:"sub_type,omitempty"`
	Index      string      `json:"index,omitempty"`
	Parameters []textParam `json:"parameters"`
}

type templateMessage struct {
	MessagingProduct string `json:"messaging_product"`
	To               string `json:"to"`
	Type             string `json:"type"`
	Template         struct {
		Name       string            `json:"name"`
		Language   map[string]string `json:"language"`
		Components []component       `json:"components"`
	} `json:"template"`
}

func (c *Cloud) SendCode(ctx context.Context, phone, code string) error {
	msg := templateMessage{MessagingProduct: "whatsapp", To: strings.TrimPrefix(phone, "+"), Type: "template"}
	msg.Template.Name = c.cfg.Template
	msg.Template.Language = map[string]string{"code": c.cfg.Language}
	param := []textParam{{Type: "text", Text: code}}
	msg.Template.Components = []component{
		{Type: "body", Parameters: param},
		// The copy-code button carries the code too.
		{Type: "button", SubType: "url", Index: "0", Parameters: param},
	}
	body, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.cfg.BaseURL+"/"+c.cfg.PhoneNumberID+"/messages", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("whatsapp send: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode/100 == 2 {
		return nil
	}
	var e struct {
		Error struct {
			Message string `json:"message"`
			Code    int    `json:"code"`
		} `json:"error"`
	}
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	_ = json.Unmarshal(raw, &e)
	return fmt.Errorf("whatsapp send: status %d, code %d: %s", res.StatusCode, e.Error.Code, e.Error.Message)
}
