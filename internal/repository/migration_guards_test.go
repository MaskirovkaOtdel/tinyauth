package repository

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tinyauthapp/tinyauth/internal/assets"
)

var authReworkMigrations = []string{
	"migrations/sqlite/000012_auth_rework.up.sql",
	"migrations/sqlite/000012_auth_rework.down.sql",
	"migrations/postgres/000004_auth_rework.up.sql",
	"migrations/postgres/000004_auth_rework.down.sql",
}

func TestAuthReworkMigrationGuards(t *testing.T) {
	for _, path := range authReworkMigrations {
		content, err := assets.Migrations.ReadFile(path)
		require.NoError(t, err)

		for _, line := range strings.Split(string(content), "\n") {
			line = strings.TrimSpace(line)

			if strings.HasPrefix(line, "DROP TABLE") {
				assert.Contains(t, line, "DROP TABLE IF EXISTS", "%s: unguarded DROP TABLE: %s", path, line)
			}

			if strings.HasPrefix(line, "CREATE TABLE") {
				assert.Contains(t, line, "CREATE TABLE IF NOT EXISTS", "%s: unguarded CREATE TABLE: %s", path, line)
			}
		}
	}
}

func execMigrationFile(t *testing.T, db *sql.DB, path string) {
	t.Helper()

	content, err := assets.Migrations.ReadFile(path)
	require.NoError(t, err)

	for _, statement := range strings.Split(string(content), ";") {
		statement = strings.TrimSpace(statement)

		if statement == "" {
			continue
		}

		// Skip chunks that only contain comments
		lines := strings.Split(statement, "\n")
		onlyComments := true

		for _, line := range lines {
			line = strings.TrimSpace(line)

			if line != "" && !strings.HasPrefix(line, "--") {
				onlyComments = false
			}
		}

		if onlyComments {
			continue
		}

		_, err := db.Exec(statement)
		require.NoError(t, err, "statement from %s failed: %s", path, statement)
	}
}

func TestAuthReworkMigrationReplayOnPartialSchema(t *testing.T) {
	db, err := sql.Open("sqlite", "file::memory:?cache=shared")
	require.NoError(t, err)

	defer db.Close()

	// The up migration must succeed on an empty database, where the tables
	// it drops do not exist yet (the manual-repair replay scenario).
	execMigrationFile(t, db, "migrations/sqlite/000012_auth_rework.up.sql")

	// Down and up again must both be replayable.
	execMigrationFile(t, db, "migrations/sqlite/000012_auth_rework.down.sql")
	execMigrationFile(t, db, "migrations/sqlite/000012_auth_rework.up.sql")

	var name string
	err = db.QueryRow(`SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'oidc_consents'`).Scan(&name)
	require.NoError(t, err)
	assert.Equal(t, "oidc_consents", name)
}
