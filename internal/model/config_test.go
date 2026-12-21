package model

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestConfigValidateTLSInsecureWarnings(t *testing.T) {
	tests := []struct {
		description string
		setup       func(*Config)
		expected    string
	}{
		{
			description: "LDAP insecure warns about disabled TLS verification",
			setup: func(c *Config) {
				c.LDAP.Insecure = true
			},
			expected: "LDAP TLS certificate verification is disabled",
		},
		{
			description: "OAuth provider insecure warns and names the provider",
			setup: func(c *Config) {
				c.OAuth.Providers = map[string]OAuthServiceConfig{
					"github": {Insecure: true},
				}
			},
			expected: "OAuth provider github has TLS certificate verification disabled",
		},
		{
			description: "No insecure setting produces no TLS verification warning",
			setup:       func(c *Config) {},
			expected:    "",
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			config := NewDefaultConfiguration(DetectRuntimeEnv())
			test.setup(config)

			result := config.Validate()

			found := false
			for _, warning := range result.Warnings {
				if test.expected != "" && strings.Contains(warning, test.expected) {
					found = true
				}
				if test.expected == "" {
					assert.NotContains(t, warning, "TLS certificate verification is disabled")
				}
			}
			if test.expected != "" {
				assert.True(t, found, "expected a warning containing %q, got %v", test.expected, result.Warnings)
			}
		})
	}
}
