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

func nonceColumnInfo(t *testing.T, db *sql.DB) (notNull int, defaultValue sql.NullString) {
	t.Helper()

	rows, err := db.Query(`PRAGMA table_info("oidc_sessions")`)
	require.NoError(t, err)
	defer rows.Close()

	for rows.Next() {
		var (
			cid          int
			name         string
			columnType   string
			primaryKey   int
			defaultValue sql.NullString
		)

		err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey)
		require.NoError(t, err)

		if name == "nonce" {
			return notNull, defaultValue
		}

		notNull = -1
	}

	require.NoError(t, rows.Err())
	t.Fatal("oidc_sessions has no nonce column")

	return -1, sql.NullString{}
}

func newSQLiteMigrator(t *testing.T, db *sql.DB) *migrate.Migrate {
	t.Helper()

	source, err := iofs.New(assets.Migrations, "migrations/sqlite")
	require.NoError(t, err)

	target, err := sqlite3.WithInstance(db, &sqlite3.Config{})
	require.NoError(t, err)

	migrator, err := migrate.NewWithInstance("iofs", source, "sqlite3", target)
	require.NoError(t, err)

	return migrator
}

func openScratchSQLite(t *testing.T) *sql.DB {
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

func insertOIDCSession(t *testing.T, db *sql.DB, sub string, nonce any) {
	t.Helper()

	_, err := db.Exec(
		`INSERT INTO "oidc_sessions" (
			"sub", "access_token_hash", "refresh_token_hash", "scope",
			"client_id", "token_expires_at", "refresh_token_expires_at",
			"nonce", "userinfo_json"
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sub, "access-"+sub, "refresh-"+sub, "openid", "client", 1, 2, nonce, "{}",
	)
	require.NoError(t, err)
}

func TestSQLiteNonceNotNullAfterFullMigration(t *testing.T) {
	db, err := SetupSQLite(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)

	t.Cleanup(func() {
		require.NoError(t, db.Close())
	})

	notNull, defaultValue := nonceColumnInfo(t, db)
	assert.Equal(t, 1, notNull, "nonce must be NOT NULL after all migrations")
	require.True(t, defaultValue.Valid)
	assert.Equal(t, `""`, defaultValue.String)

	_, err = db.Exec(
		`INSERT INTO "oidc_sessions" (
			"sub", "access_token_hash", "refresh_token_hash", "scope",
			"client_id", "token_expires_at", "refresh_token_expires_at",
			"nonce", "userinfo_json"
		) VALUES (?, ?, ?, ?, ?, ?, ?, NULL, ?)`,
		"user-null", "access-null", "refresh-null", "openid", "client", 1, 2, "{}",
	)
	assert.Error(t, err, "inserting a NULL nonce must fail after the migration")
}

func TestMigration000013NonceRebuild(t *testing.T) {
	db := openScratchSQLite(t)
	migrator := newSQLiteMigrator(t, db)

	// Migrate to the version before the fix and check the drift is real.
	err := migrator.Migrate(12)
	require.NoError(t, err)

	notNull, _ := nonceColumnInfo(t, db)
	assert.Equal(t, 0, notNull, "nonce must still be nullable at version 12")

	insertOIDCSession(t, db, "user-with-nonce", "nonce-value")
	insertOIDCSession(t, db, "user-without-nonce", nil)

	// Apply the remaining migrations.
	err = migrator.Up()
	require.NoError(t, err)

	version, dirty, err := migrator.Version()
	require.NoError(t, err)
	assert.Equal(t, uint(13), version)
	assert.False(t, dirty)

	notNull, defaultValue := nonceColumnInfo(t, db)
	assert.Equal(t, 1, notNull, "nonce must be NOT NULL at version 13")
	require.True(t, defaultValue.Valid)
	assert.Equal(t, `""`, defaultValue.String)

	// Both rows survive, the NULL nonce is backfilled with the default.
	nonces := make(map[string]string)

	rows, err := db.Query(`SELECT "sub", "nonce" FROM "oidc_sessions" ORDER BY "sub"`)
	require.NoError(t, err)
	defer rows.Close()

	for rows.Next() {
		var sub, nonce string
		require.NoError(t, rows.Scan(&sub, &nonce))
		nonces[sub] = nonce
	}

	require.NoError(t, rows.Err())
	assert.Equal(t, map[string]string{
		"user-with-nonce":    "nonce-value",
		"user-without-nonce": "",
	}, nonces)

	// The down migration restores the nullable column and keeps the rows.
	err = migrator.Steps(-1)
	require.NoError(t, err)

	notNull, _ = nonceColumnInfo(t, db)
	assert.Equal(t, 0, notNull, "nonce must be nullable again after the down migration")

	var count int
	err = db.QueryRow(`SELECT COUNT(*) FROM "oidc_sessions"`).Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 2, count)
}
