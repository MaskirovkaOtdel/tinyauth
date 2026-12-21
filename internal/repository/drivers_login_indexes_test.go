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

var loginPathIndexNames = []string{
	"identities_provider_lookup",
	"users_username_lookup",
	"users_email_lookup",
}

func openLoginIndexScratchSQLite(t *testing.T) *sql.DB {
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

func newLoginIndexMigrator(t *testing.T, db *sql.DB) *migrate.Migrate {
	t.Helper()

	source, err := iofs.New(assets.Migrations, "migrations/sqlite")
	require.NoError(t, err)

	target, err := sqlite3.WithInstance(db, &sqlite3.Config{})
	require.NoError(t, err)

	migrator, err := migrate.NewWithInstance("iofs", source, "sqlite3", target)
	require.NoError(t, err)

	return migrator
}

func loginIndexExists(t *testing.T, db *sql.DB, name string) bool {
	t.Helper()

	var count int
	err := db.QueryRow(`SELECT COUNT(*) FROM "sqlite_master" WHERE "type" = 'index' AND "name" = ?`, name).Scan(&count)
	require.NoError(t, err)

	return count == 1
}

func TestLoginPathIndexesMigration(t *testing.T) {
	db := openLoginIndexScratchSQLite(t)
	migrator := newLoginIndexMigrator(t, db)

	err := migrator.Up()
	require.NoError(t, err)

	for _, name := range loginPathIndexNames {
		assert.True(t, loginIndexExists(t, db, name), "expected index %s to exist after migrating up", name)
	}

	err = migrator.Steps(-1)
	require.NoError(t, err)

	for _, name := range loginPathIndexNames {
		assert.False(t, loginIndexExists(t, db, name), "expected index %s to be dropped after migrating down", name)
	}

	err = migrator.Up()
	require.NoError(t, err)

	for _, name := range loginPathIndexNames {
		assert.True(t, loginIndexExists(t, db, name), "expected index %s to exist after migrating up again", name)
	}
}

func TestLoginPathIndexesUsedByLookups(t *testing.T) {
	db := openLoginIndexScratchSQLite(t)
	migrator := newLoginIndexMigrator(t, db)

	err := migrator.Up()
	require.NoError(t, err)

	tests := []struct {
		description string
		query       string
		args        []any
		index       string
	}{
		{
			description: "identity lookup by provider triple uses the provider index",
			query:       `EXPLAIN QUERY PLAN SELECT * FROM "identities" WHERE "provider_type" = ? AND "provider" = ? AND "provider_user_id" = ?`,
			args:        []any{"oauth", "github", "123"},
			index:       "identities_provider_lookup",
		},
		{
			description: "user lookup by username uses the username index",
			query:       `EXPLAIN QUERY PLAN SELECT * FROM "users" WHERE "username" = ?`,
			args:        []any{"someone"},
			index:       "users_username_lookup",
		},
		{
			description: "user lookup by email uses the email index",
			query:       `EXPLAIN QUERY PLAN SELECT * FROM "users" WHERE "email" = ?`,
			args:        []any{"someone@example.com"},
			index:       "users_email_lookup",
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
