package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/steveiliop56/ding"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tinyauthapp/tinyauth/internal/model"
	"github.com/tinyauthapp/tinyauth/internal/utils/logger"
)

// fakeTailscaleAPI serves the two tailnet list endpoints the service
// reads and records the authorization header it was called with.
type fakeTailscaleAPI struct {
	server *httptest.Server

	mu          sync.Mutex
	authHeaders []string
	status      int
}

func newFakeTailscaleAPI(t *testing.T) *fakeTailscaleAPI {
	t.Helper()

	fake := &fakeTailscaleAPI{}

	mux := http.NewServeMux()

	mux.HandleFunc("/devices", func(w http.ResponseWriter, r *http.Request) {
		fake.recordAuth(r)

		if fake.status != 0 {
			w.WriteHeader(fake.status)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"devices": []map[string]any{
				{
					"addresses": []string{"100.64.0.1"},
					"user":      "alice@example.com",
					"name":      "alice-laptop",
				},
				{
					// Tagged devices are infrastructure, not users:
					// Whois must skip them even when the address matches.
					"addresses": []string{"100.64.0.2"},
					"user":      "alice@example.com",
					"name":      "tagged-server",
					"tags":      []string{"tag:server"},
				},
			},
		})
	})

	mux.HandleFunc("/users", func(w http.ResponseWriter, r *http.Request) {
		fake.recordAuth(r)

		if fake.status != 0 {
			w.WriteHeader(fake.status)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"users": []map[string]any{
				{
					"id":          "user-1",
					"displayName": "Alice Example",
					"loginName":   "alice@example.com",
				},
			},
		})
	})

	fake.server = httptest.NewServer(mux)
	t.Cleanup(fake.server.Close)

	return fake
}

func (f *fakeTailscaleAPI) recordAuth(r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.authHeaders = append(f.authHeaders, r.Header.Get("Authorization"))
}

// pointTailscaleAPIAt redirects the package level API URL builders at the
// fake server for the duration of the test.
func pointTailscaleAPIAt(t *testing.T, fake *fakeTailscaleAPI) {
	t.Helper()

	origDevices := tailscaleAPIDeviceList
	origUsers := tailscaleAPIUserList

	tailscaleAPIDeviceList = func(string) string { return fake.server.URL + "/devices" }
	tailscaleAPIUserList = func(string) string { return fake.server.URL + "/users" }

	t.Cleanup(func() {
		tailscaleAPIDeviceList = origDevices
		tailscaleAPIUserList = origUsers
	})
}

func tailscaleTestConfig() *model.Config {
	return &model.Config{
		Tailscale: model.TailscaleConfig{
			Enabled:       true,
			Tailnet:       "example.ts.net",
			APIToken:      "test-api-token",
			CacheDuration: 60,
		},
	}
}

func TestTailscaleServiceWhois(t *testing.T) {
	log := logger.NewLogger().WithTestConfig()
	log.Init()

	fake := newFakeTailscaleAPI(t)
	pointTailscaleAPIAt(t, fake)

	svc, err := NewTailscaleService(TailscaleServiceInput{
		Ding:   ding.New(context.TODO()),
		Config: tailscaleTestConfig(),
		Log:    log,
		Ctx:    context.TODO(),
	})
	require.NoError(t, err)
	require.NotNil(t, svc)

	// The constructor fetches both lists with the configured API token.
	require.NotEmpty(t, fake.authHeaders)
	for _, header := range fake.authHeaders {
		assert.Equal(t, "Bearer test-api-token", header)
	}

	whois, err := svc.Whois("100.64.0.1")
	require.NoError(t, err)
	require.NotNil(t, whois)
	assert.Equal(t, "user-1", whois.UserID)
	assert.Equal(t, "alice@example.com", whois.LoginName)
	assert.Equal(t, "Alice Example", whois.DisplayName)
	assert.Equal(t, "alice-laptop", whois.NodeName)

	// Tagged devices never resolve to a user.
	whois, err = svc.Whois("100.64.0.2")
	require.NoError(t, err)
	assert.Nil(t, whois)

	// Unknown addresses resolve to no user, not an error.
	whois, err = svc.Whois("100.64.9.9")
	require.NoError(t, err)
	assert.Nil(t, whois)
}

func TestTailscaleServiceConstructorValidation(t *testing.T) {
	log := logger.NewLogger().WithTestConfig()
	log.Init()

	newService := func(cfg *model.Config) (*TailscaleService, error) {
		return NewTailscaleService(TailscaleServiceInput{
			Ding:   ding.New(context.TODO()),
			Config: cfg,
			Log:    log,
			Ctx:    context.TODO(),
		})
	}

	// Disabled integration is a nil service, not an error.
	cfg := tailscaleTestConfig()
	cfg.Tailscale.Enabled = false

	svc, err := newService(cfg)
	require.NoError(t, err)
	assert.Nil(t, svc)

	cfg = tailscaleTestConfig()
	cfg.Tailscale.Tailnet = ""

	_, err = newService(cfg)
	require.ErrorContains(t, err, "tailnet not set")

	cfg = tailscaleTestConfig()
	cfg.Tailscale.APIToken = ""

	_, err = newService(cfg)
	require.ErrorContains(t, err, "api token not set")
}

func TestTailscaleServiceConstructorAPIError(t *testing.T) {
	log := logger.NewLogger().WithTestConfig()
	log.Init()

	fake := newFakeTailscaleAPI(t)
	fake.status = http.StatusUnauthorized
	pointTailscaleAPIAt(t, fake)

	_, err := NewTailscaleService(TailscaleServiceInput{
		Ding:   ding.New(context.TODO()),
		Config: tailscaleTestConfig(),
		Log:    log,
		Ctx:    context.TODO(),
	})
	require.ErrorContains(t, err, "failed to get device list")
}
