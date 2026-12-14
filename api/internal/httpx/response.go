// Package httpx holds small helpers for consistent JSON responses.
package httpx

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Error writes {"error": {"code": ..., "message": ...}} and aborts the chain.
func Error(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, errorBody{Error: errorDetail{Code: code, Message: message}})
}

func BadRequest(c *gin.Context, message string) {
	Error(c, http.StatusBadRequest, "bad_request", message)
}

func Internal(c *gin.Context) {
	Error(c, http.StatusInternalServerError, "internal_error", "something went wrong")
}
