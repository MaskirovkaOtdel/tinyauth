/*
Two cleanup routines run every 30 minutes and both filter purely on
expiry columns. The database cleanup routine deletes expired login
sessions with DeleteExpiredSessions (expires_at < now), and the OIDC
service cleanup routine deletes expired OIDC sessions with
DeleteExpiredOIDCSessions (token_expires_at < now AND
refresh_token_expires_at < now). Neither table has an index on those
columns, so both deletes full-scan their table on every tick and the
cost grows linearly with the number of stored sessions.

Add an index on sessions.expires_at and a composite index on the two
oidc_sessions expiry columns, in the order the delete filters on
them.

Numbering note: this migration is 000015 (sqlite) / 000007
(postgres) because 000013 / 000005 and 000014 / 000006 are already
claimed by other in-flight branches; all of them get renumbered into
one sequence before any of this ships.
*/

CREATE INDEX "sessions_expires_at_lookup" ON "sessions" ("expires_at");

CREATE INDEX "oidc_sessions_expiry_lookup" ON "oidc_sessions" ("token_expires_at", "refresh_token_expires_at");
