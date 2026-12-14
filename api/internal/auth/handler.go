package auth

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"escrow-marketplace/api/internal/db"
	"escrow-marketplace/api/internal/httpx"
	"escrow-marketplace/api/internal/whatsapp"
)

type Handler struct {
	svc    *Service
	tokens *TokenManager
	cookie CookieOptions
}

// CookieOptions controls the session cookie.
type CookieOptions struct {
	// Secure sends the cookie over HTTPS only.
	Secure bool
	// CrossSite is for a web app and API on different sites (no shared
	// domain): SameSite=None, so the browser sends the cookie on the web
	// app's cross-site calls, and Partitioned (CHIPS), so it is kept only for
	// that web app. Browsers that block third-party cookies may still refuse
	// it; serving both from one domain avoids this. Requires Secure.
	CrossSite bool
}

func NewHandler(svc *Service, tokens *TokenManager, cookie CookieOptions) *Handler {
	return &Handler{svc: svc, tokens: tokens, cookie: cookie}
}

// UserResponse is the public shape of a user: never include password_hash.
type UserResponse struct {
	ID            string    `json:"id"`
	Email         string    `json:"email"`
	Name          string    `json:"name"`
	Role          string    `json:"role"`
	Phone         *string   `json:"phone"`
	EmailVerified bool      `json:"email_verified"`
	PhoneVerified bool      `json:"phone_verified"`
	CreatedAt     time.Time `json:"created_at"`
}

func toUserResponse(u db.User) UserResponse {
	return UserResponse{
		ID: u.ID.String(), Email: u.Email, Name: u.Name, Role: u.Role, Phone: u.Phone,
		EmailVerified: u.EmailVerifiedAt != nil, PhoneVerified: u.PhoneVerifiedAt != nil,
		CreatedAt: u.CreatedAt,
	}
}

type registerRequest struct {
	Email    string `json:"email" binding:"required,email,max=254"`
	Name     string `json:"name" binding:"required,min=2,max=100"`
	Password string `json:"password" binding:"required,min=8,max=72"`
	// Admins are never created through public registration.
	Role string `json:"role" binding:"required,oneof=buyer seller"`
	// Optional WhatsApp number; checked and normalized by the service.
	Phone     string `json:"phone" binding:"max=30"`
	VerifyVia string `json:"verify_via" binding:"omitempty,oneof=email whatsapp"`
}

type phoneCodeRequest struct {
	Email string `json:"email" binding:"required,email,max=254"`
}

type verifyPhoneRequest struct {
	Email string `json:"email" binding:"required,email,max=254"`
	Code  string `json:"code" binding:"required,len=6,numeric"`
}

type verifyEmailRequest struct {
	Token string `json:"token" binding:"required,max=100"`
}

type resendVerificationRequest struct {
	Email string `json:"email" binding:"required,email,max=254"`
}

type loginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

func (h *Handler) Register(c *gin.Context) {
	var req registerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	if req.VerifyVia == "" {
		req.VerifyVia = ViaEmail
	}
	user, err := h.svc.Register(c.Request.Context(), RegisterInput(req))
	switch {
	case errors.Is(err, ErrEmailTaken):
		httpx.Error(c, http.StatusConflict, "email_taken", err.Error())
		return
	case errors.Is(err, ErrInvalidPhone), errors.Is(err, ErrPhoneRequired):
		httpx.FieldError(c, "phone", err.Error())
		return
	case errors.Is(err, ErrWhatsAppUnavailable):
		httpx.FieldError(c, "verify_via", err.Error())
		return
	case err != nil:
		slog.Error("register failed", "err", err)
		httpx.Internal(c)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"user": toUserResponse(user), "verify_via": req.VerifyVia})
}

func (h *Handler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	user, token, err := h.svc.Login(c.Request.Context(), req.Email, req.Password)
	if errors.Is(err, ErrInvalidCredentials) {
		httpx.Error(c, http.StatusUnauthorized, "invalid_credentials", err.Error())
		return
	}
	if errors.Is(err, ErrNotVerified) {
		// The password was right, so the user may see how to verify.
		var phone *string
		if user.Phone != nil {
			masked := whatsapp.Mask(*user.Phone)
			phone = &masked
		}
		httpx.ErrorWithDetails(c, http.StatusForbidden, "account_not_verified", err.Error(), gin.H{
			"email": user.Email, "whatsapp": phone, "whatsapp_enabled": h.svc.WhatsAppEnabled(),
		})
		return
	}
	if err != nil {
		slog.Error("login failed", "err", err)
		httpx.Internal(c)
		return
	}
	h.setSessionCookie(c, token, int(h.tokens.TTL().Seconds()))
	c.JSON(http.StatusOK, gin.H{"user": toUserResponse(user)})
}

// VerifyEmail confirms an address from the emailed link and logs the user in.
func (h *Handler) VerifyEmail(c *gin.Context) {
	var req verifyEmailRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	user, token, err := h.svc.VerifyEmail(c.Request.Context(), req.Token)
	if errors.Is(err, ErrInvalidLink) {
		httpx.Error(c, http.StatusBadRequest, "invalid_token", err.Error())
		return
	}
	if err != nil {
		slog.Error("verify email failed", "err", err)
		httpx.Internal(c)
		return
	}
	h.setSessionCookie(c, token, int(h.tokens.TTL().Seconds()))
	c.JSON(http.StatusOK, gin.H{"user": toUserResponse(user)})
}

// VerificationMethods tells the web app which ways to verify it can offer.
func (h *Handler) VerificationMethods(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"email": true, "whatsapp": h.svc.WhatsAppEnabled()})
}

// SendPhoneCode answers 202 whether or not a code was sent.
func (h *Handler) SendPhoneCode(c *gin.Context) {
	var req phoneCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	err := h.svc.SendPhoneCode(c.Request.Context(), req.Email)
	if errors.Is(err, ErrWhatsAppUnavailable) {
		httpx.Error(c, http.StatusServiceUnavailable, "whatsapp_unavailable", err.Error())
		return
	}
	if err != nil {
		slog.Error("send whatsapp code failed", "err", err)
		httpx.Internal(c)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{
		"message": "If this account has a WhatsApp number waiting for confirmation, a new code is on its way.",
	})
}

// VerifyPhone checks a WhatsApp code and logs the user in.
func (h *Handler) VerifyPhone(c *gin.Context) {
	var req verifyPhoneRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	user, token, err := h.svc.VerifyPhone(c.Request.Context(), req.Email, req.Code)
	switch {
	case errors.Is(err, ErrInvalidCode):
		httpx.Error(c, http.StatusBadRequest, "invalid_code", err.Error())
		return
	case errors.Is(err, ErrCodeExpired):
		httpx.Error(c, http.StatusBadRequest, "code_expired", err.Error())
		return
	case errors.Is(err, ErrPhoneTaken):
		httpx.Error(c, http.StatusConflict, "phone_taken", err.Error())
		return
	case err != nil:
		slog.Error("verify whatsapp failed", "err", err)
		httpx.Internal(c)
		return
	}
	h.setSessionCookie(c, token, int(h.tokens.TTL().Seconds()))
	c.JSON(http.StatusOK, gin.H{"user": toUserResponse(user)})
}

// ResendVerification answers 202 whether or not a link was sent, so it does
// not reveal which addresses have accounts.
func (h *Handler) ResendVerification(c *gin.Context) {
	var req resendVerificationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.BindError(c, err)
		return
	}
	if err := h.svc.ResendVerification(c.Request.Context(), req.Email); err != nil {
		slog.Error("resend verification failed", "err", err)
		httpx.Internal(c)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{
		"message": "If this address has an account waiting for confirmation, a new link is on its way.",
	})
}

func (h *Handler) Logout(c *gin.Context) {
	h.setSessionCookie(c, "", -1)
	c.Status(http.StatusNoContent)
}

func (h *Handler) Me(c *gin.Context) {
	user, err := h.svc.GetByID(c.Request.Context(), UserID(c))
	if errors.Is(err, ErrUserNotFound) {
		httpx.Error(c, http.StatusUnauthorized, "unauthorized", "user no longer exists")
		return
	}
	if err != nil {
		slog.Error("get current user failed", "err", err)
		httpx.Internal(c)
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": toUserResponse(user)})
}

func (h *Handler) setSessionCookie(c *gin.Context, value string, maxAge int) {
	ck := &http.Cookie{
		Name: CookieName, Value: value, Path: "/", MaxAge: maxAge,
		Secure: h.cookie.Secure, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	}
	if h.cookie.CrossSite {
		ck.SameSite, ck.Partitioned = http.SameSiteNoneMode, true
	}
	http.SetCookie(c.Writer, ck)
}
