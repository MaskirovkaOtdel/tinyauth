/*
Restore the pre-migration sqlite definition of oidc_sessions (nullable
nonce, as created by 000010). Rows are preserved, but nonces that were
backfilled from NULL to "" by the up migration stay "" - the original
NULL values cannot be recovered.
*/

CREATE TABLE "oidc_sessions_new" (
    "sub" TEXT NOT NULL UNIQUE PRIMARY KEY,
    "access_token_hash" TEXT NOT NULL UNIQUE,
    "refresh_token_hash" TEXT NOT NULL UNIQUE,
    "scope" TEXT NOT NULL,
    "client_id" TEXT NOT NULL,
    "token_expires_at" INTEGER NOT NULL,
    "refresh_token_expires_at" INTEGER NOT NULL,
    "nonce" TEXT DEFAULT "",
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
    "nonce",
    "userinfo_json"
FROM "oidc_sessions";

DROP TABLE "oidc_sessions";

ALTER TABLE "oidc_sessions_new" RENAME TO "oidc_sessions";
