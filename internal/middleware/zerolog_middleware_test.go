package middleware

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/steveiliop56/ding"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tinyauthapp/tinyauth/internal/model"
	"github.com/tinyauthapp/tinyauth/internal/service"
	"github.com/tinyauthapp/tinyauth/internal/utils/logger"
)

// The router registers the access logger first, ahead of the CSRF and UI
// middlewares, so this test wires the same order and checks that requests
// those middlewares answer or abort on their own still get an HTTP log line.
func TestZerologMiddlewareLogsAbortedRequests(t *testing.T) {
	setup := func(t *testing.T) (*gin.Engine, *bytes.Buffer) {
		t.Helper()

		var buf bytes.Buffer

		log := logger.NewLogger().WithWriter(&buf).WithConfig(model.LogConfig{
			Level: "info",
			Json:  true,
			Streams: model.LogStreams{
				HTTP: model.LogStreamConfig{Enabled: true},
				App:  model.LogStreamConfig{Enabled: true},
			},
		})
		log.Init()

		runtime := &model.RuntimeConfig{
			CSRFCookieName: "test-csrf",
		}

		auth, err := service.NewAuthService(service.AuthServiceInput{
			Config:  &model.Config{},
			Runtime: runtime,
			Ding:    ding.New(t.Context()),
		})
		require.NoError(t, err)

		csrf := NewCSRFMiddleware(CSRFMiddlewareInput{
			CSRFService: service.NewCSRFService(service.CSRFServiceInput{
				Auth:          auth,
				RuntimeConfig: runtime,
			}),
			RuntimeConfig: runtime,
		})

		ui, err := NewUIMiddleware(UIMiddlewareInput{})
		require.NoError(t, err)

		zerolog := NewZerologMiddleware(ZerologMiddlewareInput{
			Log: log,
		})

		router := gin.New()
		router.Use(zerolog.Middleware())
		router.Use(csrf.Middleware())
		router.Use(ui.Middleware())

		handler := func(c *gin.Context) {
			c.String(http.StatusOK, "handled")
		}

		router.POST("/api/oidc/authorize-complete", handler)
		router.POST("/api/oidc/token", handler)

		return router, &buf
	}

	tests := []struct {
		description    string
		method         string
		path           string
		expectedStatus int
		expectedLogs   int
	}{
		{
			description:    "CSRF rejection is logged",
			method:         "POST",
			path:           "/api/oidc/authorize-complete",
			expectedStatus: http.StatusForbidden,
			expectedLogs:   1,
		},
		{
			description:    "UI middleware response is logged",
			method:         "GET",
			path:           "/robots.txt",
			expectedStatus: http.StatusOK,
			expectedLogs:   1,
		},
		{
			description:    "UI middleware SPA response is logged",
			method:         "GET",
			path:           "/",
			expectedStatus: http.StatusOK,
			expectedLogs:   1,
		},
		{
			description:    "Handled request is logged exactly once",
			method:         "POST",
			path:           "/api/oidc/token",
			expectedStatus: http.StatusOK,
			expectedLogs:   1,
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			router, buf := setup(t)

			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, httptest.NewRequest(test.method, test.path, nil))

			require.Equal(t, test.expectedStatus, recorder.Code)

			logLine := `"path":"` + test.path + `"`
			assert.Equal(t, test.expectedLogs, strings.Count(buf.String(), logLine))
			assert.Contains(t, buf.String(), `"status":`+strconv.Itoa(test.expectedStatus))
		})
	}
}
