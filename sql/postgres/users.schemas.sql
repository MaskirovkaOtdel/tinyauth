CREATE TABLE IF NOT EXISTS "users" (
    "uuid" TEXT PRIMARY KEY,
    "username" TEXT NOT NULL,
    "email" TEXT NOT NULL,
    "name" TEXT NOT NULL
);

CREATE INDEX "users_username_lookup" ON "users" ("username");

CREATE INDEX "users_email_lookup" ON "users" ("email");
