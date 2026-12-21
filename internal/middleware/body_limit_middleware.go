package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// MaxRequestBodyBytes bounds how much of a request body tinyauth is
// willing to read into memory. Every endpoint binds small structs
// (login credentials, token requests, TOTP codes), so 1 MiB is far
// above any legitimate payload while still capping what a single
// unauthenticated POST can make the server allocate.
const MaxRequestBodyBytes = 1 << 20

// BodyLimitMiddleware wraps the body of every request in an
// http.MaxBytesReader. Handlers that bind the body (BindJSON,
// ShouldBindJSON, form parsing) surface a read error once the limit
// is exceeded and reject the request, instead of reading an unbounded
// body into memory first.
func BodyLimitMiddleware() gin.HandlerFunc {
	return bodyLimitMiddleware(MaxRequestBodyBytes)
}

func bodyLimitMiddleware(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		}

		c.Next()
	}
}
