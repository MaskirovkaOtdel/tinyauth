/*
Identities are looked up by their provider triple in
GetIdentityByProviderIDs, a sqlc :one query, and ensureIdentity treats
the triple as the identity key (get, then create or update). Nothing in
the schema enforced it, so duplicate rows for one triple made the
lookup return an arbitrary first row.

Add a unique index on the triple. Every login flow populates all three
columns (local uses "local:" plus the username, LDAP the entry DN, OAuth
the sub claim or a synthesized provider email subject, Tailscale its
user id), so no partial index is needed.

Users deliberately get no unique index on username or email: the
linking modes treat the two as alternative keys, and a login whose
non-key attribute differs from an existing row intentionally creates a
second user row for the same username or email (see
TestIdentityService_Linking). Enforcing uniqueness there would change
login semantics, not just the schema.

If a database already contains duplicate triples, index creation fails
and the migration aborts without modifying any row. Remove the duplicate
identities by hand (keeping the row whose sessions should survive),
then restart tinyauth so the migration can run again.
*/

CREATE UNIQUE INDEX "identities_provider_unique" ON "identities" ("provider_type", "provider", "provider_user_id");
