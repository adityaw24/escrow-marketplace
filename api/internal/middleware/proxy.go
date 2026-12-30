package middleware

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"escrow-marketplace/api/internal/httpx"
)

const proxySecretHeader = "X-Proxy-Secret"

// Proxy recognises requests that Vercel passed on from the web app's address:
// it adds the secret. Their client IP is in Vercel's own header, which Vercel
// always overwrites, so it is copied to clientIPHeader, the header the router
// reads. With required, other requests are refused, except the paths in
// direct: otherwise anyone could skip Vercel by calling the API's own address.
func Proxy(secret, clientIPHeader string, required bool, direct func(path string) bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Request.Header
		via := secret != "" && subtle.ConstantTimeCompare([]byte(h.Get(proxySecretHeader)), []byte(secret)) == 1
		h.Del(proxySecretHeader)
		if via {
			// Server Components send the secret without a visitor's address.
			if ip := strings.TrimSpace(h.Get("X-Vercel-Forwarded-For")); ip != "" {
				h.Set(clientIPHeader, ip)
			}
		} else if required && !direct(c.Request.URL.Path) {
			httpx.Error(c, http.StatusForbidden, "forbidden", "use the web app's address")
			return
		}
		c.Next()
	}
}
