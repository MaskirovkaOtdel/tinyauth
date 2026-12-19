package service

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tinyauthapp/tinyauth/internal/model"
	"github.com/tinyauthapp/tinyauth/internal/utils/logger"
)

func TestNewTailscaleServiceUnreadableTokenFile(t *testing.T) {
	log := logger.NewLogger().WithTestConfig()
	log.Init()

	config := &model.Config{
		Tailscale: model.TailscaleConfig{
			Enabled:      true,
			Tailnet:      "example.ts.net",
			APITokenFile: filepath.Join(t.TempDir(), "missing-token"),
		},
	}

	_, err := NewTailscaleService(TailscaleServiceInput{
		Config: config,
		Log:    log,
		Ctx:    context.Background(),
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to load tailscale api token")
	assert.Contains(t, err.Error(), "failed to read secret file")
}
