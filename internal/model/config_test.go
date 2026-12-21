package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfigValidateSessionExpiry(t *testing.T) {
	tests := []struct {
		description string
		expiry      int
		valid       bool
	}{
		{
			description: "zero session expiry is rejected",
			expiry:      0,
			valid:       false,
		},
		{
			description: "negative session expiry is rejected",
			expiry:      -300,
			valid:       false,
		},
		{
			description: "positive session expiry is accepted",
			expiry:      3600,
			valid:       true,
		},
		{
			description: "default session expiry is accepted",
			expiry:      86400,
			valid:       true,
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			cfg := NewDefaultConfiguration(RuntimeEnvUnknown)
			cfg.Auth.SessionExpiry = test.expiry

			res := cfg.Validate()

			if test.valid {
				assert.Empty(t, res.Errors)
				return
			}

			require.Len(t, res.Errors, 1)
			assert.Contains(t, res.Errors[0], "session expiry")
		})
	}
}
