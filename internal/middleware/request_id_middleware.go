package middleware

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/dig"
)

// RequestIDHeader is the header used to propagate a request identifier. An
// incoming value is honoured so a proxy or client can correlate its own logs
// with ours, otherwise a fresh one is generated.
const RequestIDHeader = "X-Request-ID"

// requestIDKey is the gin context key the identifier is stored under.
const requestIDKey = "request_id"

type requestIDContextKey struct{}

// RequestIDMiddleware assigns every request an identifier, exposes it on the
// response headers and makes it available to handlers and the access logger
// so a request can be followed across log lines.
type RequestIDMiddleware struct{}

type RequestIDMiddlewareInput struct {
	dig.In
}

func NewRequestIDMiddleware(i RequestIDMiddlewareInput) *RequestIDMiddleware {
	return &RequestIDMiddleware{}
}

func (m *RequestIDMiddleware) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader(RequestIDHeader)

		if id == "" || len(id) > 128 {
			id = uuid.NewString()
		}

		c.Set(requestIDKey, id)
		c.Header(RequestIDHeader, id)

		ctx := context.WithValue(c.Request.Context(), requestIDContextKey{}, id)
		c.Request = c.Request.WithContext(ctx)

		c.Next()
	}
}

// RequestID returns the identifier assigned to the request handled by the
// given gin context, or an empty string if there is none.
func RequestID(c *gin.Context) string {
	return c.GetString(requestIDKey)
}

// RequestIDFromContext returns the identifier stored on a standard context,
// for code that no longer has access to the gin context.
func RequestIDFromContext(ctx context.Context) string {
	id, ok := ctx.Value(requestIDContextKey{}).(string)

	if !ok {
		return ""
	}

	return id
}
