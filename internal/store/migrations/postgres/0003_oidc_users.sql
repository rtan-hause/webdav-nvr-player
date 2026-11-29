-- OIDC users get a users row too, keyed on the provider (issuer) and its
-- user id (subject). Local accounts have an empty issuer and keep unique
-- usernames. For OIDC rows, username is only a display name (email,
-- preferred_username or subject) and can repeat.
ALTER TABLE users DROP CONSTRAINT users_username_key;
ALTER TABLE users ALTER COLUMN password_hash SET DEFAULT '';
ALTER TABLE users ADD COLUMN issuer TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN subject TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX users_local ON users (username) WHERE issuer = '';
CREATE UNIQUE INDEX users_oidc ON users (issuer, subject) WHERE issuer <> '';

-- Every session belongs to a users row. Password sessions are matched up by
-- name here. OIDC sessions from before this change have no row to point at,
-- stay NULL and are signed out on their next use.
ALTER TABLE sessions ADD COLUMN user_id BIGINT REFERENCES users (id) ON DELETE CASCADE;
UPDATE sessions SET user_id = (SELECT users.id FROM users WHERE users.username = sessions.username AND users.issuer = '');
CREATE INDEX sessions_user ON sessions (user_id);
