package bootstrap

import (
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRemoveStaleSocket(t *testing.T) {
	t.Run("missing path is a no-op", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "missing.sock")

		err := removeStaleSocket(path)

		assert.NoError(t, err)
	})

	t.Run("regular file is refused and left in place", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "important.txt")

		err := os.WriteFile(path, []byte("do not delete"), 0o644)
		require.NoError(t, err)

		err = removeStaleSocket(path)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "non-socket file")

		contents, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, "do not delete", string(contents))
	})

	t.Run("stale socket file is removed", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "tinyauth.sock")

		listener, err := net.Listen("unix", path)
		require.NoError(t, err)
		require.NoError(t, listener.Close())

		err = removeStaleSocket(path)

		assert.NoError(t, err)

		_, err = os.Stat(path)
		assert.True(t, os.IsNotExist(err))
	})
}
