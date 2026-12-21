package postgres

import (
	"database/sql"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tinyauthapp/tinyauth/internal/repository"
)

func TestMapErr(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		sentinel error
	}{
		{
			name:     "unique violation matches ErrAlreadyExists",
			err:      &pgconn.PgError{Code: "23505", ConstraintName: "users_pkey"},
			sentinel: repository.ErrAlreadyExists,
		},
		{
			name:     "no rows matches ErrNotFound",
			err:      sql.ErrNoRows,
			sentinel: repository.ErrNotFound,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := mapErr(tc.err)
			require.Error(t, err)
			assert.ErrorIs(t, err, tc.sentinel)

			// The original driver error stays recoverable for logging.
			assert.ErrorIs(t, err, tc.err)
		})
	}

	t.Run("foreign key violation is not a uniqueness failure", func(t *testing.T) {
		err := mapErr(&pgconn.PgError{Code: "23503"})
		require.Error(t, err)
		assert.NotErrorIs(t, err, repository.ErrAlreadyExists)
	})

	t.Run("unrelated errors pass through unchanged", func(t *testing.T) {
		other := errors.New("connection refused")
		assert.Equal(t, other, mapErr(other))
	})

	t.Run("nil stays nil", func(t *testing.T) {
		assert.NoError(t, mapErr(nil))
	})
}
