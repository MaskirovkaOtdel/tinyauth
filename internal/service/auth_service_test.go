package service

import (
	"context"
	"errors"
	"testing"

	"github.com/steveiliop56/ding"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tinyauthapp/tinyauth/internal/model"
	"github.com/tinyauthapp/tinyauth/internal/test"
	"github.com/tinyauthapp/tinyauth/internal/utils/logger"
)

func TestIsEmailWhitelistedUsesProviderSpecificList(t *testing.T) {
	log := logger.NewLogger().WithTestConfig()
	log.Init()

	policyEngine, err := NewPolicyEngine(PolicyEngineInput{
		Log: log,
		Config: &model.Config{
			Auth: model.AuthConfig{
				ACLs: model.ACLsConfig{
					Policy: string(PolicyAllow),
				},
			},
		},
	})

	require.NoError(t, err)

	auth := &AuthService{
		log: log,
		runtime: &model.RuntimeConfig{
			OAuthWhitelist: []string{"global@example.com"},
			OAuthProviders: map[string]model.OAuthServiceConfig{
				"github": {
					Whitelist: []string{"github@example.com"},
				},
				"pocketid": {
					Whitelist: []string{"pocket@example.com"},
				},
				"gitlab": {
					Whitelist: []string{},
				},
			},
		},
		policyEngine: policyEngine,
	}

	assert.True(t, auth.IsEmailWhitelisted("github", "github@example.com"))
	assert.False(t, auth.IsEmailWhitelisted("github", "pocket@example.com"))
	assert.True(t, auth.IsEmailWhitelisted("pocketid", "pocket@example.com"))
	assert.True(t, auth.IsEmailWhitelisted("google", "global@example.com"))
	assert.True(t, auth.IsEmailWhitelisted("gitlab", "global@example.com"))
	assert.False(t, auth.IsEmailWhitelisted("gitlab", "unknown@example.com"))
}

func TestAuthenticateBasicAuthLockoutIsSeparateFromLogin(t *testing.T) {
	log := logger.NewLogger().WithTestConfig()
	log.Init()

	cfg, runtime := test.CreateTestConfigs(t)

	ctx := context.TODO()
	dg := ding.New(ctx)

	policyEngine, err := NewPolicyEngine(PolicyEngineInput{
		Log:    log,
		Config: &cfg,
	})
	require.NoError(t, err)

	auth, err := NewAuthService(AuthServiceInput{
		Log:          log,
		Config:       &cfg,
		Runtime:      &runtime,
		Ding:         dg,
		PolicyEngine: policyEngine,
	})
	require.NoError(t, err)

	// Lock the basic auth channel with failed attempts, as happens when a
	// protected application forwards its own credentials in the
	// Authorization header
	for range cfg.Auth.LoginMaxRetries {
		_, err := auth.AuthenticateBasicAuth("testuser", "wrongpassword")
		require.ErrorIs(t, err, ErrUserInvalidPassword)
	}

	_, err = auth.AuthenticateBasicAuth("testuser", "password")
	require.Error(t, err)
	_, locked := errors.AsType[AccountLockedError](err)
	assert.True(t, locked, "basic auth channel should be locked, got: %v", err)

	// The interactive login is a separate lockout and stays usable
	user, err := auth.Authenticate("testuser", "password")
	require.NoError(t, err)
	require.NotNil(t, user)

	// The reverse also holds: locking the interactive login does not lock
	// basic auth
	auth.ClearLoginAttempts()

	for range cfg.Auth.LoginMaxRetries {
		_, err := auth.Authenticate("testuser", "wrongpassword")
		require.ErrorIs(t, err, ErrUserInvalidPassword)
	}

	_, err = auth.Authenticate("testuser", "password")
	require.Error(t, err)
	_, locked = errors.AsType[AccountLockedError](err)
	assert.True(t, locked, "interactive login should be locked, got: %v", err)

	user, err = auth.AuthenticateBasicAuth("testuser", "password")
	require.NoError(t, err)
	require.NotNil(t, user)
}
