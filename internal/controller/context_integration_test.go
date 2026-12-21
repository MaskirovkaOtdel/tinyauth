package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/steveiliop56/ding"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tinyauthapp/tinyauth/internal/middleware"
	"github.com/tinyauthapp/tinyauth/internal/model"
	"github.com/tinyauthapp/tinyauth/internal/service"
	"github.com/tinyauthapp/tinyauth/internal/test"
	"github.com/tinyauthapp/tinyauth/internal/utils/logger"
)

// TestContextMiddlewareControllerIntegration exercises the composition the
// other controller suites stub away: a real session cookie goes through the
// real NewContextMiddleware into real controllers. The controller suites
// inject model.UserContext with a stub middleware and the middleware suite
// stops at a capture handler, so a wiring regression between the two (the
// middleware stops populating a field a controller trusts, the session
// lookup changes shape) would pass both suites without this test.
func TestContextMiddlewareControllerIntegration(t *testing.T) {
	gin.SetMode(gin.TestMode)

	log := logger.NewLogger().WithTestConfig()
	log.Init()

	cfg, runtime := test.CreateTestConfigs(t)

	ctx := context.TODO()
	dg := ding.New(ctx)

	tdb, err := test.NewTestDatabase()
	require.NoError(t, err)

	storeFactory := service.NewStoreFactory(service.StoreFactoryInput{
		DatabaseType: model.DatabaseTypeSQLite,
		Database:     tdb.DB(),
	})

	policyEngine, err := service.NewPolicyEngine(service.PolicyEngineInput{
		Log:    log,
		Config: &cfg,
	})
	require.NoError(t, err)

	broker := service.NewOAuthBrokerService(service.OAuthBrokerServiceInput{
		Log:     log,
		Runtime: &runtime,
		Ctx:     ctx,
		Ding:    dg,
	})

	authService, err := service.NewAuthService(service.AuthServiceInput{
		Log:          log,
		Config:       &cfg,
		Runtime:      &runtime,
		Ding:         dg,
		LDAP:         nil,
		Tailscale:    nil,
		PolicyEngine: policyEngine,
	})
	require.NoError(t, err)

	identitySvc, err := service.NewIdentityService(service.IdentityServiceInput{
		StoreFactory: storeFactory,
		Config:       &cfg,
		Runtime:      &runtime,
	})
	require.NoError(t, err)

	sessionSvc := service.NewSessionsService(service.SessionsServiceInput{
		StoreFactory: storeFactory,
		Identity:     identitySvc,
		Config:       &cfg,
		Runtime:      &runtime,
	})

	oidcService, err := service.NewOIDCService(service.OIDCServiceInput{
		Log:          log,
		Config:       &cfg,
		Runtime:      &runtime,
		StoreFactory: storeFactory,
		Ding:         dg,
	})
	require.NoError(t, err)

	contextMiddleware := middleware.NewContextMiddleware(middleware.ContextMiddlewareInput{
		Log:              log,
		RuntimeConfig:    &runtime,
		StaticConfig:     &cfg,
		AuthService:      authService,
		BrokerService:    broker,
		TailscaleService: nil,
		Identity:         identitySvc,
		Session:          sessionSvc,
	})

	newRouter := func() *gin.Engine {
		router := gin.New()
		router.Use(contextMiddleware.Middleware())

		mainGroup := router.Group("")
		apiGroup := router.Group("/api")

		NewContextController(ContextControllerInput{
			Log:         log,
			Config:      &cfg,
			Runtime:     &runtime,
			RouterGroup: apiGroup,
			CSRFService: service.NewCSRFService(service.CSRFServiceInput{RuntimeConfig: &runtime}),
		})

		NewUserController(UserControllerInput{
			Log:           log,
			RuntimeConfig: &runtime,
			RouterGroup:   apiGroup,
			AuthService:   authService,
			Identity:      identitySvc,
			Sessions:      sessionSvc,
		})

		NewOIDCController(OIDCControllerInput{
			Log:             log,
			OIDCService:     oidcService,
			RuntimeConfig:   &runtime,
			SessionsService: sessionSvc,
			RouterGroup:     apiGroup,
			MainRouter:      mainGroup,
		})

		return router
	}

	seedSession := func(t *testing.T, totpPending bool) string {
		t.Helper()

		ident, err := identitySvc.Store(ctx, service.StoreIdentityParams{
			Username:       "testuser",
			Email:          "testuser@example.com",
			Name:           "Test User",
			ProviderID:     "local",
			ProviderType:   model.ProviderLocal,
			ProviderUserID: "local:testuser",
		})
		require.NoError(t, err)

		sess, err := sessionSvc.Create(ctx, ident.UUID, model.SessionContext{
			Local: model.SessionLocalContext{
				TOTPPending: totpPending,
			},
		})
		require.NoError(t, err)

		return sess.UUID
	}

	withCookie := func(req *http.Request, sessionUUID string) *http.Request {
		req.AddCookie(&http.Cookie{Name: runtime.SessionCookieName, Value: sessionUUID})
		return req
	}

	getUserContext := func(t *testing.T, router *gin.Engine, req *http.Request) UserContextResponse {
		t.Helper()

		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)
		require.Equal(t, http.StatusOK, recorder.Code)

		var res UserContextResponse
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &res))
		return res
	}

	t.Run("session cookie flows through the real middleware into the context controller", func(t *testing.T) {
		sessionUUID := seedSession(t, false)

		req := withCookie(httptest.NewRequest("GET", "/api/context/user", nil), sessionUUID)
		recorder := httptest.NewRecorder()
		newRouter().ServeHTTP(recorder, req)
		require.Equal(t, http.StatusOK, recorder.Code)

		var res UserContextResponse
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &res))

		assert.Equal(t, 200, res.Status)
		assert.True(t, res.Auth.Authenticated)
		assert.Equal(t, "testuser", res.Auth.Username)
		assert.Equal(t, "Test User", res.Auth.Name)
		assert.Equal(t, "testuser@example.com", res.Auth.Email)
		assert.Equal(t, "local", res.Auth.ProviderID)
		assert.False(t, res.TOTP.Pending)

		// The middleware renews the session and re-issues the cookie on
		// the way through; the controller response must carry it.
		cookies := recorder.Result().Cookies()
		require.Len(t, cookies, 1)
		assert.Equal(t, runtime.SessionCookieName, cookies[0].Name)
		assert.Equal(t, sessionUUID, cookies[0].Value)
	})

	t.Run("no cookie yields an unauthenticated user context", func(t *testing.T) {
		res := getUserContext(t, newRouter(), httptest.NewRequest("GET", "/api/context/user", nil))

		assert.Equal(t, 401, res.Status)
		assert.False(t, res.Auth.Authenticated)
		assert.Empty(t, res.Auth.Username)
	})

	t.Run("unknown session cookie yields an unauthenticated user context", func(t *testing.T) {
		req := withCookie(httptest.NewRequest("GET", "/api/context/user", nil), "does-not-exist")
		res := getUserContext(t, newRouter(), req)

		assert.Equal(t, 401, res.Status)
		assert.False(t, res.Auth.Authenticated)
	})

	t.Run("TOTP pending session is not authenticated but reports the pending state", func(t *testing.T) {
		sessionUUID := seedSession(t, true)

		req := withCookie(httptest.NewRequest("GET", "/api/context/user", nil), sessionUUID)
		res := getUserContext(t, newRouter(), req)

		assert.False(t, res.Auth.Authenticated)
		assert.True(t, res.TOTP.Pending)
		assert.Equal(t, "testuser", res.Auth.Username)
	})

	t.Run("logout through the real middleware deletes the seeded session", func(t *testing.T) {
		sessionUUID := seedSession(t, false)
		router := newRouter()

		req := withCookie(httptest.NewRequest("POST", "/api/user/logout", nil), sessionUUID)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)
		require.Equal(t, http.StatusOK, recorder.Code)

		// The deleted session no longer authenticates through the middleware.
		res := getUserContext(t, router, withCookie(httptest.NewRequest("GET", "/api/context/user", nil), sessionUUID))
		assert.Equal(t, 401, res.Status)
		assert.False(t, res.Auth.Authenticated)
	})

	authorizeQuery := func(prompt string) string {
		q := url.Values{}
		q.Set("scope", "openid profile")
		q.Set("response_type", "code")
		q.Set("client_id", "some-client-id")
		q.Set("redirect_uri", "https://test.example.com/callback")
		q.Set("state", "state-123")
		if prompt != "" {
			q.Set("prompt", prompt)
		}
		return q.Encode()
	}

	t.Run("authorize with prompt none and no session fails with login_required", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/authorize?"+authorizeQuery("none"), nil)
		recorder := httptest.NewRecorder()
		newRouter().ServeHTTP(recorder, req)

		require.Equal(t, http.StatusFound, recorder.Code)
		location, err := url.Parse(recorder.Header().Get("Location"))
		require.NoError(t, err)
		assert.Equal(t, "login_required", location.Query().Get("error"))
	})

	t.Run("authorize with prompt none and a real session cookie reaches the consent screen", func(t *testing.T) {
		sessionUUID := seedSession(t, false)

		req := withCookie(httptest.NewRequest("GET", "/authorize?"+authorizeQuery("none"), nil), sessionUUID)
		recorder := httptest.NewRecorder()
		newRouter().ServeHTTP(recorder, req)

		require.Equal(t, http.StatusFound, recorder.Code)
		location := recorder.Header().Get("Location")
		assert.True(t, strings.HasPrefix(location, oidcService.GetIssuer()+"/oidc/authorize?"), "unexpected location: %s", location)
		assert.Contains(t, location, "oidc_ticket=")
	})

	t.Run("authorize complete with a real session cookie issues a code", func(t *testing.T) {
		sessionUUID := seedSession(t, false)
		router := newRouter()

		// Drive the authorize step first so the ticket comes from the
		// real flow, not from a hand-built request.
		req := withCookie(httptest.NewRequest("GET", "/authorize?"+authorizeQuery(""), nil), sessionUUID)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)
		require.Equal(t, http.StatusFound, recorder.Code)

		location, err := url.Parse(recorder.Header().Get("Location"))
		require.NoError(t, err)
		ticket := location.Query().Get("oidc_ticket")
		require.NotEmpty(t, ticket)

		body, err := json.Marshal(AuthorizeCompleteRequest{Ticket: ticket})
		require.NoError(t, err)

		completeReq := withCookie(httptest.NewRequest("POST", "/api/oidc/authorize-complete", strings.NewReader(string(body))), sessionUUID)
		completeReq.Header.Set("Content-Type", "application/json")
		completeRecorder := httptest.NewRecorder()
		router.ServeHTTP(completeRecorder, completeReq)
		require.Equal(t, http.StatusOK, completeRecorder.Code)

		var res map[string]any
		require.NoError(t, json.Unmarshal(completeRecorder.Body.Bytes(), &res))
		redirectURI, ok := res["redirect_uri"].(string)
		require.True(t, ok)
		assert.True(t, strings.HasPrefix(redirectURI, "https://test.example.com/callback?code="), "unexpected redirect_uri: %s", redirectURI)
		assert.Contains(t, redirectURI, "state=state-123")
	})

	t.Run("authorize complete without a session cookie does not issue a code", func(t *testing.T) {
		sessionUUID := seedSession(t, false)
		router := newRouter()

		req := withCookie(httptest.NewRequest("GET", "/authorize?"+authorizeQuery(""), nil), sessionUUID)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)
		require.Equal(t, http.StatusFound, recorder.Code)

		location, err := url.Parse(recorder.Header().Get("Location"))
		require.NoError(t, err)
		ticket := location.Query().Get("oidc_ticket")
		require.NotEmpty(t, ticket)

		body, err := json.Marshal(AuthorizeCompleteRequest{Ticket: ticket})
		require.NoError(t, err)

		completeReq := httptest.NewRequest("POST", "/api/oidc/authorize-complete", strings.NewReader(string(body)))
		completeReq.Header.Set("Content-Type", "application/json")
		completeRecorder := httptest.NewRecorder()
		router.ServeHTTP(completeRecorder, completeReq)
		require.Equal(t, http.StatusOK, completeRecorder.Code)

		var res map[string]any
		require.NoError(t, json.Unmarshal(completeRecorder.Body.Bytes(), &res))
		redirectURI, ok := res["redirect_uri"].(string)
		require.True(t, ok)
		assert.Contains(t, redirectURI, oidcService.GetIssuer()+"/error")
	})
}
