package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBodyLimitMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)

	type payload struct {
		Username string `json:"username"`
	}

	setup := func(limit int64) *gin.Engine {
		engine := gin.New()
		engine.Use(bodyLimitMiddleware(limit))
		engine.POST("/login", func(c *gin.Context) {
			var body payload
			if err := c.ShouldBindJSON(&body); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
				return
			}
			c.JSON(http.StatusOK, gin.H{"username": body.Username})
		})
		return engine
	}

	tests := []struct {
		description string
		limit       int64
		body        string
		expected    int
	}{
		{
			description: "body under the limit binds normally",
			limit:       1024,
			body:        `{"username": "someone"}`,
			expected:    http.StatusOK,
		},
		{
			description: "body over the limit is rejected instead of read in full",
			limit:       16,
			body:        `{"username": "` + strings.Repeat("a", 256) + `"}`,
			expected:    http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")

			setup(tt.limit).ServeHTTP(recorder, req)

			assert.Equal(t, tt.expected, recorder.Code)
		})
	}
}

func TestBodyLimitMiddlewareDefaultLimit(t *testing.T) {
	require.Equal(t, int64(1<<20), int64(MaxRequestBodyBytes))
}
