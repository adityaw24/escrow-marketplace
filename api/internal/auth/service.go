package auth

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"escrow-marketplace/api/internal/db"
)

var (
	ErrEmailTaken         = errors.New("email already registered")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrUserNotFound       = errors.New("user not found")
)

// dummyHash is verified when the email does not exist, so a failed login
// takes about the same time whether or not the account exists.
var dummyHash, _ = HashPassword("dummy-password-for-timing")

type Service struct {
	q      *db.Queries
	tokens *TokenManager
}

func NewService(q *db.Queries, tokens *TokenManager) *Service {
	return &Service{q: q, tokens: tokens}
}

type RegisterInput struct {
	Email    string
	Name     string
	Password string
	Role     string
}

func (s *Service) Register(ctx context.Context, in RegisterInput) (db.User, error) {
	hash, err := HashPassword(in.Password)
	if err != nil {
		return db.User{}, err
	}
	user, err := s.q.CreateUser(ctx, db.CreateUserParams{
		Email:        normalizeEmail(in.Email),
		Name:         strings.TrimSpace(in.Name),
		PasswordHash: hash,
		Role:         in.Role,
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return db.User{}, ErrEmailTaken
	}
	return user, err
}

// Login returns the user and a signed access token.
func (s *Service) Login(ctx context.Context, email, password string) (db.User, string, error) {
	user, err := s.q.GetUserByEmail(ctx, normalizeEmail(email))
	if errors.Is(err, pgx.ErrNoRows) {
		_, _ = VerifyPassword(password, dummyHash)
		return db.User{}, "", ErrInvalidCredentials
	}
	if err != nil {
		return db.User{}, "", err
	}
	ok, err := VerifyPassword(password, user.PasswordHash)
	if err != nil {
		return db.User{}, "", err
	}
	if !ok {
		return db.User{}, "", ErrInvalidCredentials
	}
	token, err := s.tokens.Issue(user.ID, user.Role)
	if err != nil {
		return db.User{}, "", err
	}
	return user, token, nil
}

func (s *Service) GetByID(ctx context.Context, id uuid.UUID) (db.User, error) {
	user, err := s.q.GetUserByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return db.User{}, ErrUserNotFound
	}
	return user, err
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
