package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"escrow-marketplace/api/internal/db"
	"escrow-marketplace/api/internal/mail"
)

var (
	ErrEmailTaken         = errors.New("email already registered")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrUserNotFound       = errors.New("user not found")
	ErrEmailNotVerified   = errors.New("confirm your email address before logging in: check your inbox for the link")
	ErrInvalidLink        = errors.New("this verification link is invalid or has expired")
)

// dummyHash is verified when the email does not exist, so a failed login
// takes about the same time whether or not the account exists.
var dummyHash, _ = HashPassword("dummy-password-for-timing")

// Verification configures how new accounts confirm their email address.
type Verification struct {
	// Mailer sends the links. Nil writes them to the log instead.
	Mailer mail.Sender
	// WebURL is the web app: links point to WebURL/verify-email.
	WebURL string
	// TTL is how long a link works. Zero means 24 hours.
	TTL time.Duration
	// ResendGap is the least time between two links to one user. Zero means a minute.
	ResendGap time.Duration
}

// sendTimeout bounds one email delivery, within the server's write timeout.
const sendTimeout = 20 * time.Second

type Service struct {
	q      *db.Queries
	tokens *TokenManager
	verify Verification
}

func NewService(q *db.Queries, tokens *TokenManager, v Verification) *Service {
	if v.Mailer == nil {
		v.Mailer = mail.LogSender{}
	}
	if v.TTL <= 0 {
		v.TTL = 24 * time.Hour
	}
	if v.ResendGap <= 0 {
		v.ResendGap = time.Minute
	}
	v.WebURL = strings.TrimRight(v.WebURL, "/")
	return &Service{q: q, tokens: tokens, verify: v}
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
	if err != nil {
		return db.User{}, err
	}
	// The account exists either way: if the email cannot be sent now, the
	// user asks for another link from the login page.
	if err := s.sendVerification(ctx, user); err != nil {
		slog.Error("send verification email failed", "user_id", user.ID, "err", err)
	}
	return user, nil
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
	// Checked only after the password, so this does not reveal to strangers
	// whether an address has an unverified account.
	if user.EmailVerifiedAt == nil {
		return db.User{}, "", ErrEmailNotVerified
	}
	token, err := s.tokens.Issue(user.ID, user.Role)
	if err != nil {
		return db.User{}, "", err
	}
	return user, token, nil
}

// VerifyEmail confirms the address a link was sent to and logs its user in:
// it returns the user and a signed access token. Each link works once.
func (s *Service) VerifyEmail(ctx context.Context, token string) (db.User, string, error) {
	if token == "" {
		return db.User{}, "", ErrInvalidLink
	}
	user, err := s.q.ConsumeEmailVerificationToken(ctx, hashToken(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return db.User{}, "", ErrInvalidLink
	}
	if err != nil {
		return db.User{}, "", err
	}
	// Older links to the same address are no longer needed.
	if err := s.q.DeleteEmailVerificationTokens(ctx, user.ID); err != nil {
		slog.Warn("delete used verification tokens failed", "user_id", user.ID, "err", err)
	}
	access, err := s.tokens.Issue(user.ID, user.Role)
	if err != nil {
		return db.User{}, "", err
	}
	return user, access, nil
}

// ResendVerification sends a new link to an unverified account. It does
// nothing, and returns no error, when the address has no account, is
// already verified, or was sent a link less than ResendGap ago: the caller
// answers the same way in every case, so it cannot be used to probe accounts.
func (s *Service) ResendVerification(ctx context.Context, email string) error {
	user, err := s.q.GetUserByEmail(ctx, normalizeEmail(email))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if user.EmailVerifiedAt != nil {
		return nil
	}
	last, err := s.q.LastEmailVerificationSentAt(ctx, user.ID)
	if err == nil && time.Since(last) < s.verify.ResendGap {
		return nil
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if err := s.sendVerification(ctx, user); err != nil {
		slog.Error("resend verification email failed", "user_id", user.ID, "err", err)
	}
	return nil
}

// sendVerification replaces the user's links with a new one and emails it.
func (s *Service) sendVerification(ctx context.Context, user db.User) error {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	if err := s.q.DeleteEmailVerificationTokens(ctx, user.ID); err != nil {
		return err
	}
	if err := s.q.CreateEmailVerificationToken(ctx, db.CreateEmailVerificationTokenParams{
		UserID:    user.ID,
		TokenHash: hashToken(token),
		ExpiresAt: time.Now().Add(s.verify.TTL),
	}); err != nil {
		return err
	}
	link := s.verify.WebURL + "/verify-email?token=" + token
	// Finish sending even if the client hangs up: the token is already stored.
	sendCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sendTimeout)
	defer cancel()
	return s.verify.Mailer.Send(sendCtx, verificationEmail(user, link, s.verify.TTL))
}

// hashToken is what is stored for a link token: the token itself never is.
func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func verificationEmail(user db.User, link string, ttl time.Duration) mail.Message {
	expires := fmt.Sprintf("%d hours", int(ttl.Hours()))
	if ttl < 2*time.Hour {
		expires = fmt.Sprintf("%d minutes", int(ttl.Minutes()))
	}
	name := html.EscapeString(user.Name)
	href := html.EscapeString(link)
	return mail.Message{
		To:      user.Email,
		Subject: "Confirm your email for Escrow Marketplace",
		Text: "Hi " + user.Name + ",\n\n" +
			"Confirm your email address to finish creating your Escrow Marketplace account:\n\n" +
			link + "\n\n" +
			"The link works once and expires in " + expires + ". " +
			"If you did not create an account, you can ignore this email.\n",
		HTML: `<!DOCTYPE html><html><body style="margin:0;padding:24px;background:#f6f7f9;font-family:Arial,Helvetica,sans-serif;color:#111827">` +
			`<div style="max-width:480px;margin:0 auto;background:#ffffff;border:1px solid #e5e7eb;border-radius:12px;padding:32px">` +
			`<p style="margin:0 0 8px;font-size:13px;font-weight:bold;color:#047857">Escrow Marketplace</p>` +
			`<h1 style="margin:0 0 16px;font-size:20px">Confirm your email</h1>` +
			`<p style="margin:0 0 24px;font-size:15px;line-height:1.5">Hi ` + name + `, confirm your email address to finish creating your account.</p>` +
			`<a href="` + href + `" style="display:inline-block;background:#047857;color:#ffffff;text-decoration:none;font-weight:bold;font-size:15px;padding:12px 20px;border-radius:8px">Confirm email</a>` +
			`<p style="margin:24px 0 0;font-size:13px;line-height:1.5;color:#6b7280">The link works once and expires in ` + expires + `. ` +
			`If the button does not work, open this address:<br><a href="` + href + `" style="color:#047857;word-break:break-all">` + href + `</a></p>` +
			`<p style="margin:16px 0 0;font-size:13px;color:#6b7280">If you did not create an account, you can ignore this email.</p>` +
			`</div></body></html>`,
	}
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
