package middleware

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tinyauthapp/tinyauth/internal/model"
	"github.com/tinyauthapp/tinyauth/internal/utils/logger"
)

func TestRequestIDMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)

	setup := func() (*gin.Engine, *string) {
		seen := new(string)

		router := gin.New()
		router.Use(NewRequestIDMiddleware(RequestIDMiddlewareInput{}).Middleware())
		router.GET("/test", func(c *gin.Context) {
			*seen = RequestIDFromContext(c.Request.Context())
			c.Status(http.StatusOK)
		})

		return router, seen
	}

	t.Run("generates an id and returns it on the response", func(t *testing.T) {
		router, seen := setup()

		recorder := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/test", nil)
		router.ServeHTTP(recorder, req)

		id := recorder.Header().Get(RequestIDHeader)

		assert.NotEmpty(t, id)
		assert.Equal(t, id, *seen)
	})

	t.Run("honours an incoming id", func(t *testing.T) {
		router, seen := setup()

		recorder := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Set(RequestIDHeader, "my-correlation-id")
		router.ServeHTTP(recorder, req)

		assert.Equal(t, "my-correlation-id", recorder.Header().Get(RequestIDHeader))
		assert.Equal(t, "my-correlation-id", *seen)
	})
}

func TestZerologMiddlewareIncludesRequestID(t *testing.T) {
	gin.SetMode(gin.TestMode)

	var buf bytes.Buffer
	log := logger.NewLogger().WithConfig(model.LogConfig{
		Level: "trace",
		Json:  true,
		Streams: model.LogStreams{
			HTTP:  model.LogStreamConfig{Enabled: true},
			App:   model.LogStreamConfig{Enabled: true},
			Audit: model.LogStreamConfig{Enabled: true},
		},
	}).WithWriter(&buf)
	log.Init()

	router := gin.New()
	router.Use(NewRequestIDMiddleware(RequestIDMiddlewareInput{}).Middleware())
	router.Use(NewZerologMiddleware(ZerologMiddlewareInput{Log: log}).Middleware())
	router.GET("/test", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/test", nil)
	req.Header.Set(RequestIDHeader, "my-correlation-id")
	router.ServeHTTP(recorder, req)

	require.Equal(t, http.StatusOK, recorder.Code)
	assert.Contains(t, buf.String(), `"request_id":"my-correlation-id"`)
}
