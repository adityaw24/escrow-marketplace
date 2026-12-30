package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

type Claims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

type TokenManager struct {
	secret []byte
	ttl    time.Duration
}

func NewTokenManager(secret string, ttl time.Duration) *TokenManager {
	return &TokenManager{secret: []byte(secret), ttl: ttl}
}

func (m *TokenManager) TTL() time.Duration { return m.ttl }

func (m *TokenManager) Issue(userID uuid.UUID, role string) (string, error) {
	now := time.Now()
	claims := Claims{
		Role: role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(m.ttl)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
}

const ticketTTL = 30 * time.Second

// IssueTicket makes a short-lived token that only opens the chat socket of one order.
// The session cookie belongs to the web app's domain, so a socket to the API's own
// domain does not carry it; the page fetches a ticket first and puts it in the URL.
func (m *TokenManager) IssueTicket(userID uuid.UUID, orderID string) (string, error) {
	now := time.Now()
	return jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   userID.String(),
		Audience:  jwt.ClaimStrings{ticketAudience(orderID)},
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(ticketTTL)),
	}).SignedString(m.secret)
}

// ParseTicket returns the user a ticket for orderID was issued to.
func (m *TokenManager) ParseTicket(ticket, orderID string) (uuid.UUID, error) {
	claims, err := m.parse(ticket, jwt.WithAudience(ticketAudience(orderID)))
	if err != nil {
		return uuid.Nil, err
	}
	return uuid.Parse(claims.Subject)
}

func ticketAudience(orderID string) string { return "chat:" + orderID }

// Parse accepts session tokens only: a ticket has an audience and is refused.
func (m *TokenManager) Parse(token string) (*Claims, error) {
	claims, err := m.parse(token)
	if err != nil {
		return nil, err
	}
	if len(claims.Audience) != 0 {
		return nil, errors.New("not a session token")
	}
	return claims, nil
}

func (m *TokenManager) parse(token string, opts ...jwt.ParserOption) (*Claims, error) {
	claims := &Claims{}
	_, err := jwt.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) {
		return m.secret, nil
	}, append(opts, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithExpirationRequired())...)
	if err != nil {
		return nil, err
	}
	if _, err := uuid.Parse(claims.Subject); err != nil {
		return nil, errors.New("invalid subject")
	}
	return claims, nil
}
