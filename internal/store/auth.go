package store

import (
	"context"
	"database/sql"
	"errors"
)

// User is an account: a local one (password sign-in, empty Issuer) or one
// from an OIDC provider, keyed on Issuer and Subject.
type User struct {
	ID           int64
	Username     string // local: the sign-in name. OIDC: a display name, updated at each sign-in
	PasswordHash string // local accounts only
	Issuer       string
	Subject      string
}

// Session is a signed-in browser. TokenHash is the SHA-256 of the cookie value.
type Session struct {
	TokenHash  string
	UserID     int64  // 0 for a session from before users rows existed for everyone
	Username   string // the user's name when the session started, for display
	CreatedMS  int64
	SeenMS     int64
	ExpiresMS  int64
	VerifiedMS int64 // when it last proved who's using it (0: never)

	// App lock.
	UnlockedUntilMS int64 // locked from then on, if the user has passkeys
	LockMinutes     int   // how long the app can be away before it locks; 0: only when signing in
	LockEnabled     bool  // read only: the user has at least one passkey
}

// Passkey is a WebAuthn credential for the app lock.
type Passkey struct {
	ID           int64
	UserID       int64
	CredentialID []byte
	Credential   []byte // the WebAuthn library's credential record, as JSON
	Name         string
	CreatedMS    int64
	LastUsedMS   int64
}

// CountLocalUsers returns how many local (password) users exist.
func (s *Store) CountLocalUsers(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE issuer = ''`).Scan(&n)
	return n, err
}

// CreateUser adds a local user and returns its id.
func (s *Store) CreateUser(ctx context.Context, username, hash string, nowMS int64) (int64, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, s.q(`INSERT INTO users (username, password_hash, created_ms) VALUES (?, ?, ?) RETURNING id`), username, hash, nowMS).Scan(&id)
	return id, err
}

// UserByName returns a local user, or ErrNotFound.
func (s *Store) UserByName(ctx context.Context, username string) (User, error) {
	var u User
	err := s.db.QueryRowContext(ctx, s.q(`SELECT id, username, password_hash FROM users WHERE username = ? AND issuer = ''`), username).Scan(&u.ID, &u.Username, &u.PasswordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

// UpsertOIDCUser returns the id of the user with this issuer and subject,
// creating it on first sign-in. username (a display name) is updated each time.
func (s *Store) UpsertOIDCUser(ctx context.Context, issuer, subject, username string, nowMS int64) (int64, error) {
	if issuer == "" || subject == "" {
		return 0, errors.New("an OIDC user needs an issuer and a subject")
	}
	var id int64
	err := s.db.QueryRowContext(ctx, s.q(`INSERT INTO users (username, issuer, subject, created_ms) VALUES (?, ?, ?, ?)
		ON CONFLICT (issuer, subject) WHERE issuer <> '' DO UPDATE SET username = excluded.username
		RETURNING id`), username, issuer, subject, nowMS).Scan(&id)
	return id, err
}

// SetPassword replaces a local user's password hash. ErrNotFound if there's no such user.
func (s *Store) SetPassword(ctx context.Context, username, hash string) error {
	res, err := s.db.ExecContext(ctx, s.q(`UPDATE users SET password_hash = ? WHERE username = ? AND issuer = ''`), hash, username)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

const insertSession = `INSERT INTO sessions (token_hash, user_id, username, created_ms, seen_ms, expires_ms, verified_ms, unlocked_until_ms, lock_minutes) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`

func sessionArgs(x Session) []any {
	return []any{x.TokenHash, sql.NullInt64{Int64: x.UserID, Valid: x.UserID != 0}, x.Username, x.CreatedMS, x.SeenMS, x.ExpiresMS, x.VerifiedMS, x.UnlockedUntilMS, x.LockMinutes}
}

// CreateSession stores a new session.
func (s *Store) CreateSession(ctx context.Context, x Session) error {
	_, err := s.db.ExecContext(ctx, s.q(insertSession), sessionArgs(x)...)
	return err
}

// SessionByHash returns a session that hasn't expired at nowMS, or ErrNotFound.
func (s *Store) SessionByHash(ctx context.Context, tokenHash string, nowMS int64) (Session, error) {
	var x Session
	err := s.db.QueryRowContext(ctx, s.q(`SELECT token_hash, COALESCE(user_id, 0), username, created_ms, seen_ms, expires_ms, verified_ms, unlocked_until_ms, lock_minutes,
		EXISTS (SELECT 1 FROM passkeys WHERE passkeys.user_id = sessions.user_id)
		FROM sessions WHERE token_hash = ? AND expires_ms > ?`), tokenHash, nowMS).
		Scan(&x.TokenHash, &x.UserID, &x.Username, &x.CreatedMS, &x.SeenMS, &x.ExpiresMS, &x.VerifiedMS, &x.UnlockedUntilMS, &x.LockMinutes, &x.LockEnabled)
	if errors.Is(err, sql.ErrNoRows) {
		return x, ErrNotFound
	}
	return x, err
}

// TouchSession records activity and moves the expiry (sliding sessions).
func (s *Store) TouchSession(ctx context.Context, tokenHash string, seenMS, expiresMS int64) error {
	_, err := s.db.ExecContext(ctx, s.q(`UPDATE sessions SET seen_ms = ?, expires_ms = ? WHERE token_hash = ?`), seenMS, expiresMS, tokenHash)
	return err
}

// SetSessionVerified records that the session just proved who's using it.
func (s *Store) SetSessionVerified(ctx context.Context, tokenHash string, nowMS int64) error {
	_, err := s.db.ExecContext(ctx, s.q(`UPDATE sessions SET verified_ms = ? WHERE token_hash = ?`), nowMS, tokenHash)
	return err
}

// ReplaceSession signs a browser in, ending the session it had (oldHash) in
// the same transaction: either both happen or neither does.
func (s *Store) ReplaceSession(ctx context.Context, oldHash string, x Session) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, s.q(`DELETE FROM sessions WHERE token_hash = ?`), oldHash); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, s.q(insertSession), sessionArgs(x)...); err != nil {
		return err
	}
	return tx.Commit()
}

// SetSessionUnlocked sets when the session locks (0: now).
func (s *Store) SetSessionUnlocked(ctx context.Context, tokenHash string, untilMS int64) error {
	_, err := s.db.ExecContext(ctx, s.q(`UPDATE sessions SET unlocked_until_ms = ? WHERE token_hash = ?`), untilMS, tokenHash)
	return err
}

// ExtendSessionUnlocked moves when the session locks to untilMS, but only if
// it's still unlocked at nowMS and its lock time is still minutes. A presence
// ping that raced "Lock now" or a lock-time change then can't undo it.
func (s *Store) ExtendSessionUnlocked(ctx context.Context, tokenHash string, minutes int, nowMS, untilMS int64) error {
	_, err := s.db.ExecContext(ctx, s.q(`UPDATE sessions SET unlocked_until_ms = ? WHERE token_hash = ? AND lock_minutes = ? AND unlocked_until_ms > ?`), untilMS, tokenHash, minutes, nowMS)
	return err
}

// UnlockSession records a passkey check: proof of who's using the session,
// and unlocked until untilMS.
func (s *Store) UnlockSession(ctx context.Context, tokenHash string, nowMS, untilMS int64) error {
	_, err := s.db.ExecContext(ctx, s.q(`UPDATE sessions SET verified_ms = ?, unlocked_until_ms = ? WHERE token_hash = ?`), nowMS, untilMS, tokenHash)
	return err
}

// SetLockMinutes changes the session's lock time and when it next locks.
func (s *Store) SetLockMinutes(ctx context.Context, tokenHash string, minutes int, untilMS int64) error {
	_, err := s.db.ExecContext(ctx, s.q(`UPDATE sessions SET lock_minutes = ?, unlocked_until_ms = ? WHERE token_hash = ?`), minutes, untilMS, tokenHash)
	return err
}

// DeleteSession signs one browser out.
func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := s.db.ExecContext(ctx, s.q(`DELETE FROM sessions WHERE token_hash = ?`), tokenHash)
	return err
}

// DeleteOtherSessions signs out every session except keepHash (empty keeps none).
// With userID set it only touches that user's sessions.
func (s *Store) DeleteOtherSessions(ctx context.Context, userID int64, keepHash string) (int64, error) {
	res, err := s.db.ExecContext(ctx, s.q(`DELETE FROM sessions WHERE token_hash <> ? AND (? = 0 OR user_id = ?)`), keepHash, userID, userID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// PruneSessions deletes expired sessions.
func (s *Store) PruneSessions(ctx context.Context, nowMS int64) error {
	_, err := s.db.ExecContext(ctx, s.q(`DELETE FROM sessions WHERE expires_ms <= ?`), nowMS)
	return err
}

// Setting returns a stored setting; ok is false when it was never set.
func (s *Store) Setting(ctx context.Context, key string) (value string, ok bool, err error) {
	err = s.db.QueryRowContext(ctx, s.q(`SELECT value FROM settings WHERE key = ?`), key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return value, err == nil, err
}

// SetSetting stores a setting.
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, s.q(`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`), key, value)
	return err
}

// AddPasskey stores a new passkey and returns its id.
func (s *Store) AddPasskey(ctx context.Context, p Passkey) (int64, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, s.q(`INSERT INTO passkeys (user_id, credential_id, credential, name, created_ms, last_used_ms) VALUES (?, ?, ?, ?, ?, ?) RETURNING id`),
		p.UserID, p.CredentialID, string(p.Credential), p.Name, p.CreatedMS, p.LastUsedMS).Scan(&id)
	return id, err
}

// Passkeys returns a user's passkeys, oldest first.
func (s *Store) Passkeys(ctx context.Context, userID int64) ([]Passkey, error) {
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT id, user_id, credential_id, credential, name, created_ms, last_used_ms FROM passkeys WHERE user_id = ? ORDER BY id`), userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Passkey
	for rows.Next() {
		var p Passkey
		var cred string
		if err := rows.Scan(&p.ID, &p.UserID, &p.CredentialID, &cred, &p.Name, &p.CreatedMS, &p.LastUsedMS); err != nil {
			return nil, err
		}
		p.Credential = []byte(cred)
		out = append(out, p)
	}
	return out, rows.Err()
}

// PasskeyUsed saves a passkey's updated credential record (sign count and
// flags) after a check. It matches the credential id too, so a row id that
// SQLite reused for a newer passkey is left alone.
func (s *Store) PasskeyUsed(ctx context.Context, id int64, credentialID, credential []byte, nowMS int64) error {
	_, err := s.db.ExecContext(ctx, s.q(`UPDATE passkeys SET credential = ?, last_used_ms = ? WHERE id = ? AND credential_id = ?`), string(credential), nowMS, id, credentialID)
	return err
}

// DeletePasskey removes one of a user's passkeys. ErrNotFound if the user has no such passkey.
func (s *Store) DeletePasskey(ctx context.Context, userID, id int64) error {
	res, err := s.db.ExecContext(ctx, s.q(`DELETE FROM passkeys WHERE id = ? AND user_id = ?`), id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
