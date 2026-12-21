package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/moby/moby/client"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tinyauthapp/tinyauth/internal/model"
	"github.com/tinyauthapp/tinyauth/internal/utils/logger"
)

// dockerFixture is a minimal Docker API stand-in. It serves the ping,
// container list and container inspect endpoints the Docker service uses,
// with the label payload a real daemon would return for a labelled
// container.
func dockerFixture(t *testing.T) *httptest.Server {
	t.Helper()

	labels := `"tinyauth.apps.foo.config.domain": "example.com", "tinyauth.apps.foo.users.allow": "user1,user2"`

	mux := http.NewServeMux()

	mux.HandleFunc("/_ping", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("API-Version", "1.57")
		w.Header().Set("OSType", "linux")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("OK"))
	})

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		// strip the /vX.Y version prefix the client adds
		if strings.HasPrefix(path, "/v") {
			if idx := strings.Index(path[1:], "/"); idx >= 0 {
				path = path[idx+1:]
			}
		}

		w.Header().Set("Content-Type", "application/json")

		switch {
		case path == "/containers/json":
			_, _ = fmt.Fprintf(w, `[{"Id": "abc123", "Image": "some/image:latest", "Labels": {%s}}]`, labels)
		case path == "/containers/abc123/json":
			_, _ = fmt.Fprintf(w, `{"Id": "abc123", "Config": {"Labels": {%s}}, "State": {"Running": true}}`, labels)
		default:
			http.NotFound(w, r)
		}
	})

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	return server
}

func dockerFixtureService(t *testing.T) *DockerService {
	t.Helper()

	server := dockerFixture(t)

	cli, err := client.NewClientWithOpts(
		client.WithHost("tcp://"+strings.TrimPrefix(server.URL, "http://")),
		client.WithAPIVersion("1.57"),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cli.Close() })

	log := logger.NewLogger().WithTestConfig()

	return &DockerService{
		log:    log,
		client: cli,
		ctx:    context.Background(),
		apps:   make(map[string]model.App),
	}
}

func TestDockerServiceAgainstFixture(t *testing.T) {
	service := dockerFixtureService(t)

	t.Run("ping succeeds against the fixture daemon", func(t *testing.T) {
		_, err := service.client.Ping(service.ctx, client.PingOptions{NegotiateAPIVersion: true})
		require.NoError(t, err)
	})

	t.Run("sync reads apps from container labels", func(t *testing.T) {
		err := service.sync()
		require.NoError(t, err)

		found := make(map[string]model.App)
		err = service.Lookup(func(name string, app *model.App) {
			found[name] = *app
		})
		require.NoError(t, err)

		require.Contains(t, found, "foo")
		assert.Equal(t, "example.com", found["foo"].Config.Domain)
		assert.Equal(t, "user1,user2", found["foo"].Users.Allow)
	})

	t.Run("inspect sync adds the labelled app", func(t *testing.T) {
		fresh := dockerFixtureService(t)

		err := fresh.syncWithContainer("abc123")
		require.NoError(t, err)

		found := make(map[string]model.App)
		err = fresh.Lookup(func(name string, app *model.App) {
			found[name] = *app
		})
		require.NoError(t, err)
		assert.Contains(t, found, "foo")
	})
}
