package sqlite

import (
	"context"
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tinyauthapp/tinyauth/internal/repository"
)

func TestStoreErrorTaxonomy(t *testing.T) {
	db, err := repository.SetupSQLite(":memory:")
	require.NoError(t, err)

	defer db.Close()

	store := NewStore(New(db))
	ctx := context.Background()

	params := repository.CreateUserParams{
		UUID:     "user-uuid",
		Username: "alice",
		Email:    "alice@example.com",
		Name:     "Alice",
	}

	_, err = store.CreateUser(ctx, params)
	require.NoError(t, err)

	t.Run("duplicate insert matches ErrAlreadyExists", func(t *testing.T) {
		_, err := store.CreateUser(ctx, params)
		require.Error(t, err)
		assert.ErrorIs(t, err, repository.ErrAlreadyExists)
		assert.NotErrorIs(t, err, repository.ErrNotFound)
	})

	t.Run("missing row matches ErrNotFound and keeps the driver error", func(t *testing.T) {
		_, err := store.GetUserByUUID(ctx, "missing-uuid")
		require.Error(t, err)
		assert.ErrorIs(t, err, repository.ErrNotFound)
		assert.ErrorIs(t, err, sql.ErrNoRows)
	})
}
