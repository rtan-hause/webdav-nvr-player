-- OIDC users get a users row too, keyed on the provider (issuer) and its
-- user id (subject). Local accounts have an empty issuer and keep unique
-- usernames. For OIDC rows, username is only a display name (email,
-- preferred_username or subject) and can repeat. SQLite can't drop the old
-- UNIQUE constraint, so the table is rebuilt with the same ids.
CREATE TABLE users_new (
  id            INTEGER PRIMARY KEY,
  username      TEXT NOT NULL,
  password_hash TEXT NOT NULL DEFAULT '',
  issuer        TEXT NOT NULL DEFAULT '',
  subject       TEXT NOT NULL DEFAULT '',
  created_ms    INTEGER NOT NULL
);
INSERT INTO users_new (id, username, password_hash, created_ms) SELECT id, username, password_hash, created_ms FROM users;
DROP TABLE users;
ALTER TABLE users_new RENAME TO users;
CREATE UNIQUE INDEX users_local ON users (username) WHERE issuer = '';
CREATE UNIQUE INDEX users_oidc ON users (issuer, subject) WHERE issuer <> '';

-- Every session belongs to a users row. Password sessions are matched up by
-- name here. OIDC sessions from before this change have no row to point at,
-- stay NULL and are signed out on their next use.
ALTER TABLE sessions ADD COLUMN user_id INTEGER REFERENCES users (id) ON DELETE CASCADE;
UPDATE sessions SET user_id = (SELECT users.id FROM users WHERE users.username = sessions.username AND users.issuer = '');
CREATE INDEX sessions_user ON sessions (user_id);
