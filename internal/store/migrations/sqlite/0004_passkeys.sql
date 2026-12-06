-- Passkeys (WebAuthn credentials) for the app lock. credential is the
-- library's whole credential record as JSON (public key, sign count, flags,
-- transports, AAGUID, attestation), which it needs back at every check.
CREATE TABLE passkeys (
  id            INTEGER PRIMARY KEY,
  user_id       INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  credential_id BLOB NOT NULL UNIQUE,
  credential    TEXT NOT NULL,
  name          TEXT NOT NULL,
  created_ms    INTEGER NOT NULL,
  last_used_ms  INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX passkeys_user ON passkeys (user_id);

-- When this session last proved who's using it: a password or passkey check,
-- or an OIDC sign-in where the provider had just checked the user.
ALTER TABLE sessions ADD COLUMN verified_ms INTEGER NOT NULL DEFAULT 0;
