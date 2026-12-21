package loaders

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tinyauthapp/paerser/cli"
	"github.com/tinyauthapp/tinyauth/internal/model"
)

// clearTinyauthEnv removes every TINYAUTH_* variable for the duration of a
// test so cases start from a known environment, and restores them after.
func clearTinyauthEnv(t *testing.T) {
	t.Helper()

	for _, entry := range os.Environ() {
		key, value, _ := strings.Cut(entry, "=")

		if !strings.HasPrefix(key, model.DefaultNamePrefix) {
			continue
		}

		require.NoError(t, os.Unsetenv(key))

		t.Cleanup(func() {
			_ = os.Setenv(key, value)
		})
	}
}

func TestCompositeLoader(t *testing.T) {
	tests := []struct {
		description string
		file        string // config file contents, empty means no config file
		env         map[string]string
		args        []string
		done        bool
		port        int
		address     string
		logLevel    string
	}{
		{
			description: "no sources leaves the defaults untouched",
			done:        false,
			port:        3000,
			address:     "0.0.0.0",
			logLevel:    "info",
		},
		{
			description: "config file only",
			file:        "server:\n  port: 1111\n  address: 10.0.0.9\n",
			done:        true,
			port:        1111,
			address:     "10.0.0.9",
			logLevel:    "info",
		},
		{
			description: "environment only",
			env:         map[string]string{"TINYAUTH_SERVER_PORT": "2222"},
			done:        true,
			port:        2222,
			address:     "0.0.0.0",
			logLevel:    "info",
		},
		{
			description: "flags only",
			args:        []string{"--server.port=3333"},
			done:        true,
			port:        3333,
			address:     "0.0.0.0",
			logLevel:    "info",
		},
		{
			description: "environment overrides the config file and keeps its other values",
			file:        "server:\n  port: 1111\n  address: 10.0.0.9\n",
			env:         map[string]string{"TINYAUTH_SERVER_PORT": "2222"},
			done:        true,
			port:        2222,
			address:     "10.0.0.9",
			logLevel:    "info",
		},
		{
			description: "flags override the environment and the config file",
			file:        "server:\n  port: 1111\n  address: 10.0.0.9\n",
			env:         map[string]string{"TINYAUTH_SERVER_PORT": "2222"},
			args:        []string{"--server.port=3333"},
			done:        true,
			port:        3333,
			address:     "10.0.0.9",
			logLevel:    "info",
		},
		{
			description: "values from every source merge into one configuration",
			file:        "log:\n  level: error\n",
			env:         map[string]string{"TINYAUTH_SERVER_PORT": "2222"},
			args:        []string{"--server.address=192.168.1.10"},
			done:        true,
			port:        2222,
			address:     "192.168.1.10",
			logLevel:    "error",
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			clearTinyauthEnv(t)

			if test.file != "" {
				path := filepath.Join(t.TempDir(), "config.yml")
				require.NoError(t, os.WriteFile(path, []byte(test.file), 0o644))
				t.Setenv("TINYAUTH_CONFIGFILE", path)
			}

			for key, value := range test.env {
				t.Setenv(key, value)
			}

			cfg := model.NewDefaultConfiguration(model.RuntimeEnvUnknown)
			cmd := &cli.Command{Configuration: cfg}

			done, err := (&CompositeLoader{}).Load(test.args, cmd)

			require.NoError(t, err)
			assert.Equal(t, test.done, done)
			assert.Equal(t, test.port, cfg.Server.Port)
			assert.Equal(t, test.address, cfg.Server.Address)
			assert.Equal(t, test.logLevel, cfg.Log.Level)
		})
	}
}

func TestCompositeLoaderMissingConfigFile(t *testing.T) {
	clearTinyauthEnv(t)
	t.Setenv("TINYAUTH_CONFIGFILE", filepath.Join(t.TempDir(), "does-not-exist.yml"))

	cfg := model.NewDefaultConfiguration(model.RuntimeEnvUnknown)
	cmd := &cli.Command{Configuration: cfg}

	done, err := (&CompositeLoader{}).Load(nil, cmd)

	assert.False(t, done)
	assert.Error(t, err)
}
