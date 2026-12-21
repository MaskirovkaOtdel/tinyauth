package service

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tinyauthapp/tinyauth/internal/model"
	"github.com/tinyauthapp/tinyauth/pkg/cache"
	"golang.org/x/oauth2"
)

// stubOAuthService accepts the same authorization code any number of times,
// like a provider would before it notices the replay.
type stubOAuthService struct {
	tokenCalls atomic.Int32
}

func (stub *stubOAuthService) Name() string {
	return "stub"
}

func (stub *stubOAuthService) ID() string {
	return "stub"
}

func (stub *stubOAuthService) NewRandom() string {
	return "state-value"
}

func (stub *stubOAuthService) GetAuthURL(state string, verifier string) string {
	return "https://example.com/auth"
}

func (stub *stubOAuthService) GetToken(code string, verifier string) (*oauth2.Token, error) {
	stub.tokenCalls.Add(1)

	// Keep the exchange open for a bit so a racing callback has every
	// chance to reach it too.
	time.Sleep(25 * time.Millisecond)

	return &oauth2.Token{AccessToken: "access-token"}, nil
}

func (stub *stubOAuthService) GetUserinfo(token *oauth2.Token) (*model.Claims, error) {
	return &model.Claims{Email: "alice@example.com"}, nil
}

func (stub *stubOAuthService) GetConfig() model.OAuthServiceConfig {
	return model.OAuthServiceConfig{}
}

func newStubBroker(stub *stubOAuthService) *OAuthBrokerService {
	broker := &OAuthBrokerService{
		services: map[string]IOAuthService{"stub": stub},
	}
	broker.caches.flows = cache.NewCacheStore[OAuthFlow](256)

	return broker
}

func TestOAuthBrokerService_ConsumeFlowSingleCallback(t *testing.T) {
	stub := &stubOAuthService{}
	broker := newStubBroker(stub)

	flowID, ok := broker.BeginOAuthFlow("stub", OAuthCallbackParams{})
	require.True(t, ok)

	flow, ok := broker.ConsumeFlow(flowID)
	require.True(t, ok)
	assert.Equal(t, "state-value", flow.State)

	_, err := broker.FlowOAuthToken(&flow, "code")
	require.NoError(t, err)

	user, err := broker.FlowOAuthUserinfo(flow)
	require.NoError(t, err)
	assert.Equal(t, "alice@example.com", user.Email)

	_, ok = broker.ConsumeFlow(flowID)
	assert.False(t, ok)
}

func TestOAuthBrokerService_ConsumeFlowRacingCallbacks(t *testing.T) {
	stub := &stubOAuthService{}
	broker := newStubBroker(stub)

	flowID, ok := broker.BeginOAuthFlow("stub", OAuthCallbackParams{})
	require.True(t, ok)

	var completed atomic.Int32

	start := make(chan struct{})

	var wg sync.WaitGroup

	for range 2 {
		wg.Go(func() {
			<-start

			// Mirror the callback handler: consume the flow, check the
			// state, then exchange the code and load the user info.
			flow, ok := broker.ConsumeFlow(flowID)
			if !ok {
				return
			}

			if flow.State != "state-value" {
				return
			}

			_, err := broker.FlowOAuthToken(&flow, "code")
			if err != nil {
				return
			}

			_, err = broker.FlowOAuthUserinfo(flow)
			if err != nil {
				return
			}

			completed.Add(1)
		})
	}

	close(start)
	wg.Wait()

	assert.Equal(t, int32(1), completed.Load())
	assert.Equal(t, int32(1), stub.tokenCalls.Load())
}
