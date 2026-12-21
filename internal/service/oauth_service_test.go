package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tinyauthapp/tinyauth/internal/model"
	"golang.org/x/oauth2"
)

// fakeOAuthProvider is an in-process OAuth2 provider used to exercise the
// OAuth login flow end to end: authorize URL, code exchange and userinfo.
// It records what the service sent so tests can assert on the wire shape.
type fakeOAuthProvider struct {
	server *httptest.Server

	mu              sync.Mutex
	tokenRequests   []map[string]string
	userinfoAuth    string
	tokenStatus     int
	userinfoPayload map[string]any
}

func newFakeOAuthProvider(t *testing.T) *fakeOAuthProvider {
	t.Helper()

	provider := &fakeOAuthProvider{
		userinfoPayload: map[string]any{
			"sub":                "provider-user-1",
			"name":               "OAuth User",
			"preferred_username": "oauthuser",
			"email":              "oauthuser@example.com",
			"email_verified":     true,
			"groups":             []any{"dev", "ops"},
		},
	}

	mux := http.NewServeMux()

	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())

		form := map[string]string{}
		for key := range r.Form {
			form[key] = r.Form.Get(key)
		}

		if user, pass, ok := r.BasicAuth(); ok {
			form["basic_auth_user"] = user
			form["basic_auth_pass"] = pass
		}

		provider.mu.Lock()
		provider.tokenRequests = append(provider.tokenRequests, form)
		provider.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")

		if provider.tokenStatus != 0 {
			w.WriteHeader(provider.tokenStatus)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": "invalid_grant"})
			return
		}

		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "fake-access-token",
			"token_type":   "Bearer",
			"expires_in":   3600,
		})
	})

	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, r *http.Request) {
		provider.mu.Lock()
		provider.userinfoAuth = r.Header.Get("Authorization")
		provider.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(provider.userinfoPayload)
	})

	provider.server = httptest.NewServer(mux)
	t.Cleanup(provider.server.Close)

	return provider
}

func (p *fakeOAuthProvider) config() model.OAuthServiceConfig {
	return model.OAuthServiceConfig{
		ClientID:     "test-client-id",
		ClientSecret: "test-client-secret",
		RedirectURL:  "https://app.example.com/api/oauth/callback",
		Scopes:       []string{"openid", "profile", "email"},
		AuthURL:      p.server.URL + "/authorize",
		TokenURL:     p.server.URL + "/token",
		UserinfoURL:  p.server.URL + "/userinfo",
		Name:         "Fake Provider",
	}
}

func (p *fakeOAuthProvider) lastTokenRequest(t *testing.T) map[string]string {
	t.Helper()

	p.mu.Lock()
	defer p.mu.Unlock()

	require.NotEmpty(t, p.tokenRequests)
	return p.tokenRequests[len(p.tokenRequests)-1]
}

func TestOAuthServiceFlow(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	svc := NewOAuthService(provider.config(), "fake", context.Background())

	assert.Equal(t, "Fake Provider", svc.Name())
	assert.Equal(t, "fake", svc.ID())

	// The authorize URL must carry the PKCE challenge derived from the
	// verifier, the state and the configured redirect URI.
	authURL := svc.GetAuthURL("state-123", "verifier-123")
	assert.True(t, strings.HasPrefix(authURL, provider.server.URL+"/authorize?"), "unexpected auth url: %s", authURL)
	assert.Contains(t, authURL, "client_id=test-client-id")
	assert.Contains(t, authURL, "state=state-123")
	assert.Contains(t, authURL, "code_challenge=")
	assert.Contains(t, authURL, "code_challenge_method=S256")
	assert.Contains(t, authURL, "redirect_uri=https%3A%2F%2Fapp.example.com%2Fapi%2Foauth%2Fcallback")

	// Exchanging the code must send the code and the PKCE verifier to the
	// token endpoint.
	token, err := svc.GetToken("auth-code-123", "verifier-123")
	require.NoError(t, err)
	assert.Equal(t, "fake-access-token", token.AccessToken)

	form := provider.lastTokenRequest(t)
	assert.Equal(t, "authorization_code", form["grant_type"])
	assert.Equal(t, "auth-code-123", form["code"])
	assert.Equal(t, "verifier-123", form["code_verifier"])

	// Userinfo must be fetched with the access token and the claims must
	// be mapped onto the internal claims shape.
	claims, err := svc.GetUserinfo(token)
	require.NoError(t, err)

	assert.Equal(t, "Bearer fake-access-token", provider.userinfoAuth)
	assert.Equal(t, "provider-user-1", claims.Sub)
	assert.Equal(t, "OAuth User", claims.Name)
	assert.Equal(t, "oauthuser", claims.PreferredUsername)
	assert.Equal(t, "oauthuser@example.com", claims.Email)
	assert.True(t, claims.EmailVerified)
	assert.Equal(t, []any{"dev", "ops"}, claims.Groups)
}

func TestOAuthServiceTokenError(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	provider.tokenStatus = http.StatusBadRequest

	svc := NewOAuthService(provider.config(), "fake", context.Background())

	_, err := svc.GetToken("bad-code", "verifier-123")
	require.Error(t, err)
}

func TestOAuthServiceForceVerified(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	provider.userinfoPayload["email_verified"] = false

	cfg := provider.config()
	cfg.ForceVerified = true
	svc := NewOAuthService(cfg, "fake", context.Background())

	_, err := svc.GetUserinfo(mustToken(t, svc))
	require.ErrorContains(t, err, "email is not verified")

	// The same provider response is accepted when the provider is not
	// configured to force verified emails.
	cfg.ForceVerified = false
	svc = NewOAuthService(cfg, "fake", context.Background())

	claims, err := svc.GetUserinfo(mustToken(t, svc))
	require.NoError(t, err)
	assert.False(t, claims.EmailVerified)
}

func TestOAuthServiceClaimOverrides(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	provider.userinfoPayload = map[string]any{
		"sub":          "provider-user-2",
		"mail":         "override@example.com",
		"login":        "overriddenuser",
		"display_name": "Override User",
	}

	cfg := provider.config()
	cfg.Claims = model.OAuthServiceClaimsMap{
		Email:    "mail",
		Username: "login",
		Name:     "display_name",
	}
	svc := NewOAuthService(cfg, "fake", context.Background())

	claims, err := svc.GetUserinfo(mustToken(t, svc))
	require.NoError(t, err)

	assert.Equal(t, "provider-user-2", claims.Sub)
	assert.Equal(t, "override@example.com", claims.Email)
	assert.Equal(t, "overriddenuser", claims.PreferredUsername)
	assert.Equal(t, "Override User", claims.Name)
}

func mustToken(t *testing.T, svc *OAuthService) *oauth2.Token {
	t.Helper()

	token, err := svc.GetToken("auth-code-123", "verifier-123")
	require.NoError(t, err)
	return token
}
