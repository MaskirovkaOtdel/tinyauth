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

func openUniqueScratchSQLite(t *testing.T) *sql.DB {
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

func newUniqueMigrator(t *testing.T, db *sql.DB) *migrate.Migrate {
	t.Helper()

	source, err := iofs.New(assets.Migrations, "migrations/sqlite")
	require.NoError(t, err)

	target, err := sqlite3.WithInstance(db, &sqlite3.Config{})
	require.NoError(t, err)

	migrator, err := migrate.NewWithInstance("iofs", source, "sqlite3", target)
	require.NoError(t, err)

	return migrator
}

func insertUserRow(t *testing.T, db *sql.DB, uuid string, username string, email string) {
	t.Helper()

	_, err := db.Exec(
		`INSERT INTO "users" ("uuid", "username", "email", "name") VALUES (?, ?, ?, ?)`,
		uuid, username, email, username,
	)
	require.NoError(t, err)
}

func insertIdentityRow(t *testing.T, db *sql.DB, uuid string, userUUID string, provider string, providerUserID string) {
	t.Helper()

	_, err := db.Exec(
		`INSERT INTO "identities" ("uuid", "user_uuid", "provider_type", "provider", "provider_user_id", "context_json") VALUES (?, ?, ?, ?, ?, ?)`,
		uuid, userUUID, "oauth", provider, providerUserID, "{}",
	)
	require.NoError(t, err)
}

func uniqueIndexExists(t *testing.T, db *sql.DB, name string) bool {
	t.Helper()

	var count int
	err := db.QueryRow(`SELECT COUNT(*) FROM "sqlite_master" WHERE "type" = 'index' AND "name" = ?`, name).Scan(&count)
	require.NoError(t, err)

	return count == 1
}

func TestIdentitiesUniqueMigrationWithDuplicates(t *testing.T) {
	db := openUniqueScratchSQLite(t)
	migrator := newUniqueMigrator(t, db)

	// Migrate to the version before the unique index was added and seed
	// the duplicate provider triple the old schema allowed.
	require.NoError(t, migrator.Migrate(12))

	insertUserRow(t, db, "u1", "alice", "alice@example.com")
	insertIdentityRow(t, db, "i1", "u1", "github", "42")
	insertIdentityRow(t, db, "i2", "u1", "github", "42")
	insertIdentityRow(t, db, "i3", "u1", "gitlab", "42")

	// The migration must refuse to run instead of silently dropping or
	// merging the duplicate rows.
	err := migrator.Up()
	require.Error(t, err)

	var identityCount int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM "identities"`).Scan(&identityCount))
	assert.Equal(t, 3, identityCount)

	// An operator removes the duplicate by hand, keeping the row that
	// should survive, and the migration then succeeds.
	_, err = db.Exec(`DELETE FROM "identities" WHERE "uuid" = 'i2'`)
	require.NoError(t, err)

	version, dirty, err := migrator.Version()
	require.NoError(t, err)

	if dirty {
		require.NoError(t, migrator.Force(int(version)-1))
	}

	require.NoError(t, migrator.Up())
	assert.True(t, uniqueIndexExists(t, db, "identities_provider_unique"))

	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM "identities"`).Scan(&identityCount))
	assert.Equal(t, 2, identityCount)

	// The surviving schema rejects a second identity for the same
	// triple, while the same provider user id under another provider
	// stays allowed.
	_, err = db.Exec(`INSERT INTO "identities" ("uuid", "user_uuid", "provider_type", "provider", "provider_user_id", "context_json") VALUES ('i4', 'u1', 'oauth', 'github', '42', '{}')`)
	assert.Error(t, err)

	_, err = db.Exec(`INSERT INTO "identities" ("uuid", "user_uuid", "provider_type", "provider", "provider_user_id", "context_json") VALUES ('i4', 'u1', 'oauth', 'google', '42', '{}')`)
	assert.NoError(t, err)

	// The down migration drops the index again and preserves the rows.
	require.NoError(t, migrator.Steps(-1))
	assert.False(t, uniqueIndexExists(t, db, "identities_provider_unique"))

	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM "identities"`).Scan(&identityCount))
	assert.Equal(t, 3, identityCount)
}

func TestIdentitiesUniqueFullChain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")

	db, err := SetupSQLite(path)
	require.NoError(t, err)

	t.Cleanup(func() {
		require.NoError(t, db.Close())
	})

	assert.True(t, uniqueIndexExists(t, db, "identities_provider_unique"))

	insertUserRow(t, db, "u1", "alice", "alice@example.com")
	insertIdentityRow(t, db, "i1", "u1", "github", "42")

	_, err = db.Exec(`INSERT INTO "identities" ("uuid", "user_uuid", "provider_type", "provider", "provider_user_id", "context_json") VALUES ('i2', 'u1', 'oauth', 'github', '42', '{}')`)
	assert.Error(t, err)

	// Username and email intentionally stay non-unique: the linking
	// modes create a second user row when a login matches on one key
	// but not the other (see TestIdentityService_Linking).
	_, err = db.Exec(`INSERT INTO "users" ("uuid", "username", "email", "name") VALUES ('u2', 'alice', 'other@example.com', 'Alice')`)
	assert.NoError(t, err)

	_, err = db.Exec(`INSERT INTO "users" ("uuid", "username", "email", "name") VALUES ('u3', 'alice-github', 'alice@example.com', 'Alice')`)
	assert.NoError(t, err)
}
