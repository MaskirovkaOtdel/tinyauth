package main

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tinyauthapp/paerser/cli"
	"github.com/tinyauthapp/tinyauth/internal/model"
	"github.com/tinyauthapp/tinyauth/internal/utils/loaders"
)

func TestHealthcheckURL(t *testing.T) {
	tests := []struct {
		description string
		address     string
		port        int
		args        []string
		expected    string
	}{
		{
			description: "default configuration probes the loopback on the default port",
			address:     "0.0.0.0",
			port:        3000,
			expected:    "http://127.0.0.1:3000",
		},
		{
			description: "configured address and port are used",
			address:     "192.168.1.10",
			port:        8080,
			expected:    "http://192.168.1.10:8080",
		},
		{
			description: "configured loopback address and port are used",
			address:     "127.0.0.1",
			port:        8081,
			expected:    "http://127.0.0.1:8081",
		},
		{
			description: "an explicit URL argument wins over the configuration",
			address:     "192.168.1.10",
			port:        8080,
			args:        []string{"http://example.com:9000"},
			expected:    "http://example.com:9000",
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			cfg := model.NewDefaultConfiguration(model.RuntimeEnvUnknown)
			cfg.Server.Address = test.address
			cfg.Server.Port = test.port

			assert.Equal(t, test.expected, healthcheckURL(cfg, test.args))
		})
	}
}

func TestHealthcheckUsesConfigFilePort(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"status": 200, "message": "OK"}`)
	}))
	defer server.Close()

	_, port, err := net.SplitHostPort(server.Listener.Addr().String())
	require.NoError(t, err)

	// the server port only exists in the config file, no env vars are set
	configFile := filepath.Join(t.TempDir(), "config.yml")
	contents := fmt.Sprintf("server:\n  address: 127.0.0.1\n  port: %s\n", port)
	require.NoError(t, os.WriteFile(configFile, []byte(contents), 0o644))
	t.Setenv("TINYAUTH_CONFIGFILE", configFile)

	cfg := model.NewDefaultConfiguration(model.RuntimeEnvUnknown)

	// the same loader chain the root command registers, run the way paerser runs it
	chain := []cli.ResourceLoader{
		&loaders.FileLoader{},
		&loaders.FlagLoader{},
		&loaders.EnvLoader{},
	}

	cmd := healthcheckCmd(cfg, chain)

	for _, loader := range chain {
		done, err := loader.Load(nil, cmd)
		require.NoError(t, err)

		if done {
			break
		}
	}

	require.Equal(t, "127.0.0.1", cfg.Server.Address)
	require.NoError(t, cmd.Run(nil))
}
