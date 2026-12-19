/*
Postgres already defines oidc_sessions.nonce as NOT NULL (000002), so
this is a no-op in practice. It exists to keep the migration history
paired with sqlite 000013, which rebuilds the table to fix the same
column, and to enforce the constraint on any database that was created
or repaired outside the migration chain.
*/

ALTER TABLE "oidc_sessions" ALTER COLUMN "nonce" SET NOT NULL;
