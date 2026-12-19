/*
The sqlite oidc rework migration (000010) created the nonce column as
"nonce" TEXT DEFAULT "" (nullable), while the postgres rework migration
and the sqlc schema both define it as NOT NULL. Rebuild the table with
the postgres definition so both drivers enforce the same contract.

Existing rows are preserved. A NULL nonce (only reachable through manual
database edits, tinyauth itself always writes a nonce) is backfilled
with the column default "".
*/

CREATE TABLE "oidc_sessions_new" (
    "sub" TEXT NOT NULL UNIQUE PRIMARY KEY,
    "access_token_hash" TEXT NOT NULL UNIQUE,
    "refresh_token_hash" TEXT NOT NULL UNIQUE,
    "scope" TEXT NOT NULL,
    "client_id" TEXT NOT NULL,
    "token_expires_at" INTEGER NOT NULL,
    "refresh_token_expires_at" INTEGER NOT NULL,
    "nonce" TEXT NOT NULL DEFAULT "",
    "userinfo_json" TEXT NOT NULL
);

INSERT INTO "oidc_sessions_new" (
    "sub",
    "access_token_hash",
    "refresh_token_hash",
    "scope",
    "client_id",
    "token_expires_at",
    "refresh_token_expires_at",
    "nonce",
    "userinfo_json"
)
SELECT
    "sub",
    "access_token_hash",
    "refresh_token_hash",
    "scope",
    "client_id",
    "token_expires_at",
    "refresh_token_expires_at",
    COALESCE("nonce", ""),
    "userinfo_json"
FROM "oidc_sessions";

DROP TABLE "oidc_sessions";

ALTER TABLE "oidc_sessions_new" RENAME TO "oidc_sessions";
