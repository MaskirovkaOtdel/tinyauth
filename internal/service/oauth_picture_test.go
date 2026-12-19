package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tinyauthapp/tinyauth/internal/model"
)

func TestOAuthService_MapClaimsPicture(t *testing.T) {
	tests := []struct {
		name     string
		claims   map[string]any
		override string
		expected string
	}{
		{
			name:     "standard picture claim is mapped",
			claims:   map[string]any{"picture": "https://example.com/avatar.png"},
			expected: "https://example.com/avatar.png",
		},
		{
			name:     "claims.picture override selects a different claim",
			claims:   map[string]any{"picture": "https://example.com/standard.png", "avatar_url": "https://example.com/avatar.png"},
			override: "avatar_url",
			expected: "https://example.com/avatar.png",
		},
		{
			name:     "missing picture claim stays empty",
			claims:   map[string]any{"name": "Test User"},
			expected: "",
		},
		{
			name:     "non-string picture claim stays empty",
			claims:   map[string]any{"picture": 42},
			expected: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc := NewOAuthService(model.OAuthServiceConfig{
				Claims: model.OAuthServiceClaimsMap{Picture: tc.override},
			}, "test", context.Background())

			claims := svc.mapClaims(tc.claims)

			assert.Equal(t, tc.expected, claims.Picture)
		})
	}
}

func TestDefaultExtractorPicture(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, err := w.Write([]byte(`{"sub":"123","name":"Test User","email":"test@example.com","picture":"https://example.com/avatar.png"}`))
		assert.NoError(t, err)
	}))
	defer server.Close()

	svc := NewOAuthService(model.OAuthServiceConfig{}, "test", context.Background())

	claims, err := defaultExtractor(server.Client(), context.Background(), server.URL, svc.mapClaims)

	require.NoError(t, err)
	assert.Equal(t, "https://example.com/avatar.png", claims.Picture)
}

func TestGithubUserinfoResponsePicture(t *testing.T) {
	var res GithubUserinfoResponse

	err := json.Unmarshal([]byte(`{"login":"testuser","name":"Test User","avatar_url":"https://avatars.example.com/u/123","id":123}`), &res)

	require.NoError(t, err)
	assert.Equal(t, "https://avatars.example.com/u/123", res.AvatarURL)
}

func TestUserinfoFromContextOAuthPicture(t *testing.T) {
	svc := &OIDCService{}

	userContext := model.UserContext{
		Authenticated: true,
		Provider:      model.ProviderOAuth,
		OAuth: &model.OAuthContext{
			BaseContext: model.BaseContext{
				ProviderUserID: "123",
				Username:       "testuser",
				Name:           "Test User",
				Email:          "test@example.com",
			},
			Picture: "https://example.com/avatar.png",
		},
	}

	userinfo := svc.userinfoFromContext(userContext)

	assert.Equal(t, "https://example.com/avatar.png", userinfo.Picture)

	scoped := svc.compileScopedUserinfo(userinfo, "openid profile")
	assert.Equal(t, "https://example.com/avatar.png", scoped.Picture)

	scoped = svc.compileScopedUserinfo(userinfo, "openid")
	assert.Empty(t, scoped.Picture)
}
