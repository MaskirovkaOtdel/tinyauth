package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/tinyauthapp/tinyauth/internal/model"
)

func TestCreateCookieSecure(t *testing.T) {
	tests := []struct {
		name         string
		appURL       string
		secureCookie bool
		expected     bool
	}{
		{
			name:         "https app url without opt-in is secure",
			appURL:       "https://tinyauth.example.com",
			secureCookie: false,
			expected:     true,
		},
		{
			name:         "https app url with opt-in is secure",
			appURL:       "https://tinyauth.example.com",
			secureCookie: true,
			expected:     true,
		},
		{
			name:         "http app url without opt-in is not secure",
			appURL:       "http://tinyauth.example.com",
			secureCookie: false,
			expected:     false,
		},
		{
			name:         "http app url with opt-in is secure",
			appURL:       "http://tinyauth.example.com",
			secureCookie: true,
			expected:     true,
		},
		{
			name:         "empty app url without opt-in is not secure",
			appURL:       "",
			secureCookie: false,
			expected:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			auth := &AuthService{
				config: &model.Config{
					Auth: model.AuthConfig{
						SecureCookie: tt.secureCookie,
					},
				},
				runtime: &model.RuntimeConfig{
					AppURL: tt.appURL,
				},
			}

			cookie := auth.CreateCookie(CreateCookieParams{
				Name:      "tinyauth-session",
				Value:     "session-id",
				ExpiresAt: time.Now().Add(time.Hour),
			})

			assert.Equal(t, tt.expected, cookie.Secure)
			assert.True(t, cookie.HttpOnly)
		})
	}
}
