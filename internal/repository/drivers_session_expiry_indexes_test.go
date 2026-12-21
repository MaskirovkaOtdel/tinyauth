package repository

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/sqlite3"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tinyauthapp/tinyauth/internal/assets"
	_ "modernc.org/sqlite"
)

var sessionExpiryIndexNames = []string{
	"sessions_expires_at_lookup",
	"oidc_sessions_expiry_lookup",
}

func openExpiryIndexScratchSQLite(t *testing.T) *sql.DB {
	t.Helper()

	path := filepath.Join(t.TempDir(), "test.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)

	t.Cleanup(func() {
		require.NoError(t, db.Close())
	})

	return db
}

func newExpiryIndexMigrator(t *testing.T, db *sql.DB) *migrate.Migrate {
	t.Helper()

	source, err := iofs.New(assets.Migrations, "migrations/sqlite")
	require.NoError(t, err)

	target, err := sqlite3.WithInstance(db, &sqlite3.Config{})
	require.NoError(t, err)

	migrator, err := migrate.NewWithInstance("iofs", source, "sqlite3", target)
	require.NoError(t, err)

	return migrator
}

func expiryIndexExists(t *testing.T, db *sql.DB, name string) bool {
	t.Helper()

	var count int
	err := db.QueryRow(`SELECT COUNT(*) FROM "sqlite_master" WHERE "type" = 'index' AND "name" = ?`, name).Scan(&count)
	require.NoError(t, err)

	return count == 1
}

func TestSessionExpiryIndexesMigration(t *testing.T) {
	db := openExpiryIndexScratchSQLite(t)
	migrator := newExpiryIndexMigrator(t, db)

	err := migrator.Up()
	require.NoError(t, err)

	for _, name := range sessionExpiryIndexNames {
		assert.True(t, expiryIndexExists(t, db, name), "expected index %s to exist after migrating up", name)
	}

	err = migrator.Steps(-1)
	require.NoError(t, err)

	for _, name := range sessionExpiryIndexNames {
		assert.False(t, expiryIndexExists(t, db, name), "expected index %s to be dropped after migrating down", name)
	}

	err = migrator.Up()
	require.NoError(t, err)

	for _, name := range sessionExpiryIndexNames {
		assert.True(t, expiryIndexExists(t, db, name), "expected index %s to exist after migrating up again", name)
	}
}

func TestSessionExpiryIndexesUsedByCleanupDeletes(t *testing.T) {
	db := openExpiryIndexScratchSQLite(t)
	migrator := newExpiryIndexMigrator(t, db)

	err := migrator.Up()
	require.NoError(t, err)

	tests := []struct {
		description string
		query       string
		args        []any
		index       string
	}{
		{
			description: "expired session cleanup delete uses the expires_at index",
			query:       `EXPLAIN QUERY PLAN DELETE FROM "sessions" WHERE "expires_at" < ?`,
			args:        []any{int64(1767225600)},
			index:       "sessions_expires_at_lookup",
		},
		{
			description: "expired OIDC session cleanup delete uses the expiry index",
			query:       `EXPLAIN QUERY PLAN DELETE FROM "oidc_sessions" WHERE "token_expires_at" < ? AND "refresh_token_expires_at" < ?`,
			args:        []any{int64(1767225600), int64(1767225600)},
			index:       "oidc_sessions_expiry_lookup",
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			rows, err := db.Query(tt.query, tt.args...)
			require.NoError(t, err)
			defer rows.Close()

			plan := ""
			for rows.Next() {
				var id, parent, notused int
				var detail string
				require.NoError(t, rows.Scan(&id, &parent, &notused, &detail))
				plan += detail + "\n"
			}
			require.NoError(t, rows.Err())

			assert.Contains(t, plan, tt.index)
		})
	}
}
