package auth

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"escrow-marketplace/api/internal/httpx"
)

const (
	CookieName     = "access_token"
	ctxUserIDKey   = "auth.user_id"
	ctxUserRoleKey = "auth.role"
)

// RequireAuth reads the JWT from the httpOnly cookie and stores the user in the context.
func RequireAuth(tokens *TokenManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw, err := c.Cookie(CookieName)
		if err != nil || raw == "" {
			httpx.Error(c, http.StatusUnauthorized, "unauthorized", "login required")
			return
		}
		claims, err := tokens.Parse(raw)
		if err != nil {
			httpx.Error(c, http.StatusUnauthorized, "unauthorized", "invalid or expired session")
			return
		}
		c.Set(ctxUserIDKey, uuid.MustParse(claims.Subject))
		c.Set(ctxUserRoleKey, claims.Role)
		c.Next()
	}
}

// RequireRole must run after RequireAuth.
func RequireRole(roles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		role := c.GetString(ctxUserRoleKey)
		for _, r := range roles {
			if r == role {
				c.Next()
				return
			}
		}
		httpx.Error(c, http.StatusForbidden, "forbidden", "you do not have access to this resource")
	}
}

func UserID(c *gin.Context) uuid.UUID {
	id, _ := c.Get(ctxUserIDKey)
	return id.(uuid.UUID)
}
