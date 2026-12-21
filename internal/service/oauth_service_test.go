package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tinyauthapp/tinyauth/internal/model"
	"golang.org/x/oauth2"
)

// blockingServer returns a server that only answers once the request
// context is done, simulating a slow identity provider.
func blockingServer(t *testing.T, response string) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			return
		case <-time.After(30 * time.Second):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(response))
		}
	}))

	t.Cleanup(server.Close)

	return server
}

func TestOAuthServiceContextCancellation(t *testing.T) {
	tokenResponse := `{"access_token":"token","token_type":"Bearer","expires_in":3600}`

	t.Run("token exchange aborts when the caller context is cancelled", func(t *testing.T) {
		server := blockingServer(t, tokenResponse)

		svc := NewOAuthService(model.OAuthServiceConfig{
			ClientID:     "client",
			ClientSecret: "secret",
			TokenURL:     server.URL,
		}, "test")

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		start := time.Now()
		_, err := svc.GetToken(ctx, "code", "verifier")

		require.Error(t, err)
		assert.Less(t, time.Since(start), 10*time.Second)
	})

	t.Run("userinfo aborts when the caller context is cancelled", func(t *testing.T) {
		server := blockingServer(t, `{"sub":"1","email":"a@example.com","email_verified":true}`)

		svc := NewOAuthService(model.OAuthServiceConfig{
			ClientID:    "client",
			UserinfoURL: server.URL,
		}, "test")

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		start := time.Now()
		_, err := svc.GetUserinfo(ctx, &oauth2.Token{AccessToken: "token"})

		require.Error(t, err)
		assert.Less(t, time.Since(start), 10*time.Second)
	})

	t.Run("token exchange succeeds with a live context", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(tokenResponse))
		}))
		t.Cleanup(server.Close)

		svc := NewOAuthService(model.OAuthServiceConfig{
			ClientID:     "client",
			ClientSecret: "secret",
			TokenURL:     server.URL,
		}, "test")

		token, err := svc.GetToken(context.Background(), "code", "verifier")

		require.NoError(t, err)
		assert.Equal(t, "token", token.AccessToken)
	})
}
