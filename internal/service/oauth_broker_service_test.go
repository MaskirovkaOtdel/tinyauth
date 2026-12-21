package service

import (
	"context"
	"strings"
	"testing"

	"github.com/steveiliop56/ding"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tinyauthapp/tinyauth/internal/model"
	"github.com/tinyauthapp/tinyauth/internal/utils/logger"
)

func TestOAuthBrokerServiceFlow(t *testing.T) {
	log := logger.NewLogger().WithTestConfig()
	log.Init()

	provider := newFakeOAuthProvider(t)

	ctx := context.TODO()
	dg := ding.New(ctx)

	runtime := &model.RuntimeConfig{
		OAuthProviders: map[string]model.OAuthServiceConfig{
			"fake": provider.config(),
		},
	}

	broker := NewOAuthBrokerService(OAuthBrokerServiceInput{
		Log:     log,
		Runtime: runtime,
		Ding:    dg,
		Ctx:     ctx,
	})

	assert.Equal(t, []string{"fake"}, broker.GetConfiguredServices())

	svc, ok := broker.GetService("fake")
	require.True(t, ok)
	assert.Equal(t, "Fake Provider", svc.Name())

	_, ok = broker.GetService("does-not-exist")
	assert.False(t, ok)

	// Unknown services cannot start a flow.
	_, ok = broker.BeginOAuthFlow("does-not-exist", OAuthCallbackParams{})
	assert.False(t, ok)

	flowID, ok := broker.BeginOAuthFlow("fake", OAuthCallbackParams{
		RedirectURI: "https://app.example.com/continue",
	})
	require.True(t, ok)
	require.NotEmpty(t, flowID)

	flow, ok := broker.GetFlow(flowID)
	require.True(t, ok)
	assert.Equal(t, "https://app.example.com/continue", flow.CallbackParams.RedirectURI)
	assert.NotEmpty(t, flow.State)
	assert.NotEmpty(t, flow.Verifier)

	// The flow's authorize URL must use the state the broker generated
	// for this flow, otherwise the callback cannot be correlated.
	authURL, ok := broker.FlowAuthURL(flowID)
	require.True(t, ok)
	assert.True(t, strings.HasPrefix(authURL, provider.server.URL+"/authorize?"), "unexpected auth url: %s", authURL)
	assert.Contains(t, authURL, "state="+flow.State)

	_, ok = broker.FlowAuthURL("does-not-exist")
	assert.False(t, ok)

	// Userinfo before the code exchange must fail: there is no token
	// attached to the flow yet.
	_, err := broker.FlowOAuthUserinfo(flowID)
	require.ErrorContains(t, err, "oauth token not found")

	// The code exchange goes to the provider the flow was started for
	// and stores the token on the flow.
	token, err := broker.FlowOAuthToken(flowID, "auth-code-123")
	require.NoError(t, err)
	assert.Equal(t, "fake-access-token", token.AccessToken)

	form := provider.lastTokenRequest(t)
	assert.Equal(t, "auth-code-123", form["code"])
	assert.Equal(t, flow.Verifier, form["code_verifier"])

	claims, err := broker.FlowOAuthUserinfo(flowID)
	require.NoError(t, err)
	assert.Equal(t, "oauthuser@example.com", claims.Email)
	assert.Equal(t, "provider-user-1", claims.Sub)

	_, err = broker.FlowOAuthToken("does-not-exist", "auth-code-123")
	require.ErrorContains(t, err, "oauth flow not found")

	// Ending the flow removes it from the cache.
	broker.EndFlow(flowID)

	_, ok = broker.GetFlow(flowID)
	assert.False(t, ok)
}
