/*
The login path looks identities up by their provider triple
(GetIdentityByProviderIDs, run on every OAuth/LDAP login) and users by
username or email (GetUserByUsername / GetUserByEmail, every local
login). Neither table had any index beyond the uuid primary key, so
every login full-scans both tables and the cost grows linearly with
the user count.

Add plain lookup indexes on the three access paths. These are
deliberately not unique: uniqueness for the identities triple is a
separate concern, and users.username / users.email intentionally
allow duplicate rows under the linking semantics.

Numbering note: this migration is 000014 (sqlite) / 000006 (postgres)
because 000013 / 000005 are already claimed by two other in-flight
branches; all of them get renumbered into one sequence before any of
this ships.
*/

CREATE INDEX "identities_provider_lookup" ON "identities" ("provider_type", "provider", "provider_user_id");

CREATE INDEX "users_username_lookup" ON "users" ("username");

CREATE INDEX "users_email_lookup" ON "users" ("email");
