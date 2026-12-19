package model

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tinyauthapp/tinyauth/internal/repository"
)

func TestIdentityOAuthContextPictureRoundTrip(t *testing.T) {
	encoded, err := json.Marshal(IdentityContext{
		OAuth: IdentityOAuthContext{
			Groups:      "admins,users",
			DisplayName: "GitHub",
			Picture:     "https://example.com/avatar.png",
		},
	})
	require.NoError(t, err)
	assert.Contains(t, string(encoded), `"picture":"https://example.com/avatar.png"`)

	var decoded IdentityContext
	require.NoError(t, json.Unmarshal(encoded, &decoded))
	assert.Equal(t, "https://example.com/avatar.png", decoded.OAuth.Picture)
}

func TestNewFromSessionOAuthPicture(t *testing.T) {
	got, err := new(UserContext).NewFromSession(
		SessionGetResult{Session: repository.Session{CreatedAt: 1700000000}},
		IdentityResult{
			Username:       "testuser",
			Email:          "test@example.com",
			Name:           "Test User",
			Provider:       "github",
			ProviderType:   ProviderOAuth,
			ProviderUserID: "123",
			IdentityContext: IdentityContext{
				OAuth: IdentityOAuthContext{
					DisplayName: "GitHub",
					Picture:     "https://example.com/avatar.png",
				},
			},
		},
	)

	require.NoError(t, err)
	require.NotNil(t, got.OAuth)
	assert.Equal(t, "https://example.com/avatar.png", got.OAuth.Picture)
}
