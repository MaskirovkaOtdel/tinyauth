package model

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfigValidateCacheDurations(t *testing.T) {
	tests := []struct {
		name         string
		mutate       func(c *Config)
		wantError    string
		wantWarnings int
	}{
		{
			name:         "default durations are valid",
			mutate:       func(c *Config) {},
			wantWarnings: 0,
		},
		{
			name: "negative LDAP group cache TTL is an error",
			mutate: func(c *Config) {
				c.LDAP.GroupCacheTTL = -1
			},
			wantError:    "LDAP group cache TTL cannot be negative",
			wantWarnings: 0,
		},
		{
			name: "negative Tailscale cache duration is an error",
			mutate: func(c *Config) {
				c.Tailscale.CacheDuration = -5
			},
			wantError:    "Tailscale cache duration cannot be negative",
			wantWarnings: 0,
		},
		{
			name: "zero LDAP group cache TTL warns that caching is disabled",
			mutate: func(c *Config) {
				c.LDAP.GroupCacheTTL = 0
			},
			wantWarnings: 1,
		},
		{
			name: "zero Tailscale cache duration warns that caching is disabled",
			mutate: func(c *Config) {
				c.Tailscale.CacheDuration = 0
			},
			wantWarnings: 1,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := NewDefaultConfiguration(DetectRuntimeEnv())
			test.mutate(cfg)

			res := cfg.Validate()

			if test.wantError != "" {
				require.NotEmpty(t, res.Errors)
				assert.True(t, strings.Contains(strings.Join(res.Errors, ", "), test.wantError), "errors were: %v", res.Errors)
			} else {
				assert.Empty(t, res.Errors)
			}

			cacheWarnings := 0

			for _, warning := range res.Warnings {
				if strings.Contains(warning, "will not be cached") {
					cacheWarnings++
				}
			}

			assert.Equal(t, test.wantWarnings, cacheWarnings)
		})
	}
}
