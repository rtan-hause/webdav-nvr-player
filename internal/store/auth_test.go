package store

import (
	"errors"
	"testing"
)

func TestUsersSessionsSettings(t *testing.T) {
	backends(t, func(t *testing.T, s *Store) {
		if n, err := s.CountLocalUsers(ctx); err != nil || n != 0 {
			t.Fatalf("CountLocalUsers = %d, %v", n, err)
		}
		adminID, err := s.CreateUser(ctx, "admin", "hash1", t0)
		if err != nil || adminID == 0 {
			t.Fatal(adminID, err)
		}
		if _, err := s.CreateUser(ctx, "admin", "hash2", t0); err == nil {
			t.Fatal("duplicate username must fail")
		}
		u, err := s.UserByName(ctx, "admin")
		if err != nil || u.PasswordHash != "hash1" || u.ID != adminID {
			t.Fatalf("UserByName = %+v, %v", u, err)
		}
		if _, err := s.UserByName(ctx, "nobody"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("missing user: %v", err)
		}
		if err := s.SetPassword(ctx, "admin", "hash3"); err != nil {
			t.Fatal(err)
		}
		if err := s.SetPassword(ctx, "nobody", "x"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("SetPassword for a missing user: %v", err)
		}

		for _, h := range []string{"a", "b", "c"} {
			if err := s.CreateSession(ctx, Session{TokenHash: h, UserID: adminID, Username: "admin", CreatedMS: t0, SeenMS: t0, ExpiresMS: t0 + 10*sec}); err != nil {
				t.Fatal(err)
			}
		}
		if x, err := s.SessionByHash(ctx, "a", t0+5*sec); err != nil || x.UserID != adminID {
			t.Fatalf("SessionByHash = %+v, %v", x, err)
		}
		if _, err := s.SessionByHash(ctx, "a", t0+10*sec); !errors.Is(err, ErrNotFound) {
			t.Fatalf("expired session must not be found: %v", err)
		}
		if err := s.TouchSession(ctx, "a", t0+9*sec, t0+100*sec); err != nil {
			t.Fatal(err)
		}
		if x, err := s.SessionByHash(ctx, "a", t0+50*sec); err != nil || x.SeenMS != t0+9*sec {
			t.Fatalf("touched session = %+v, %v", x, err)
		}
		if n, err := s.DeleteOtherSessions(ctx, adminID+1, "a"); err != nil || n != 0 {
			t.Fatalf("DeleteOtherSessions for another user = %d, %v", n, err)
		}
		if n, err := s.DeleteOtherSessions(ctx, adminID, "a"); err != nil || n != 2 {
			t.Fatalf("DeleteOtherSessions = %d, %v", n, err)
		}
		if err := s.DeleteSession(ctx, "a"); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SessionByHash(ctx, "a", t0); !errors.Is(err, ErrNotFound) {
			t.Fatalf("deleted session: %v", err)
		}
		// ReplaceSession ends the old session and starts the new one together.
		s.CreateSession(ctx, Session{TokenHash: "r1", UserID: adminID, Username: "admin", ExpiresMS: t0 + 10*sec})
		s.CreateSession(ctx, Session{TokenHash: "r2", UserID: adminID, Username: "admin", ExpiresMS: t0 + 10*sec})
		if err := s.ReplaceSession(ctx, "r1", Session{TokenHash: "r3", UserID: adminID, Username: "admin", ExpiresMS: t0 + 10*sec}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SessionByHash(ctx, "r1", t0); !errors.Is(err, ErrNotFound) {
			t.Fatalf("replaced session: %v", err)
		}
		if _, err := s.SessionByHash(ctx, "r3", t0); err != nil {
			t.Fatalf("new session: %v", err)
		}
		// The insert fails (r2 exists), so the delete of r3 is rolled back.
		if err := s.ReplaceSession(ctx, "r3", Session{TokenHash: "r2", UserID: adminID, Username: "admin", ExpiresMS: t0 + 10*sec}); err == nil {
			t.Fatal("a duplicate token hash must fail")
		}
		if _, err := s.SessionByHash(ctx, "r3", t0); err != nil {
			t.Fatalf("a failed replace must keep the old session: %v", err)
		}
		if err := s.ReplaceSession(ctx, "", Session{TokenHash: "r4", UserID: adminID, Username: "admin", ExpiresMS: t0 + 10*sec}); err != nil {
			t.Fatalf("no old session: %v", err)
		}
		s.CreateSession(ctx, Session{TokenHash: "old", UserID: adminID, Username: "admin", ExpiresMS: t0})
		if err := s.PruneSessions(ctx, t0+1); err != nil {
			t.Fatal(err)
		}

		if _, ok, err := s.Setting(ctx, "session_days"); ok || err != nil {
			t.Fatalf("unset setting: ok=%v err=%v", ok, err)
		}
		for _, v := range []string{"30", "7"} {
			if err := s.SetSetting(ctx, "session_days", v); err != nil {
				t.Fatal(err)
			}
		}
		if v, ok, err := s.Setting(ctx, "session_days"); !ok || err != nil || v != "7" {
			t.Fatalf("Setting = %q %v %v", v, ok, err)
		}
	})
}

func TestOIDCUsers(t *testing.T) {
	backends(t, func(t *testing.T, s *Store) {
		const iss = "https://auth.example.com"
		a, err := s.UpsertOIDCUser(ctx, iss, "sub-1", "admin", t0)
		if err != nil || a == 0 {
			t.Fatal(a, err)
		}
		// The display name may match a local account's name without clashing,
		// and doesn't make the OIDC user a local one.
		local, err := s.CreateUser(ctx, "admin", "hash", t0)
		if err != nil || local == a {
			t.Fatalf("local admin next to an OIDC user named admin: %d %v", local, err)
		}
		if n, _ := s.CountLocalUsers(ctx); n != 1 {
			t.Fatalf("CountLocalUsers = %d, want 1", n)
		}
		if u, err := s.UserByName(ctx, "admin"); err != nil || u.ID != local {
			t.Fatalf("UserByName must find only the local account: %+v %v", u, err)
		}
		if err := s.SetPassword(ctx, "nobody", "x"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}

		// Signing in again finds the same row and updates the display name.
		again, err := s.UpsertOIDCUser(ctx, iss, "sub-1", "richard@example.com", t0+sec)
		if err != nil || again != a {
			t.Fatalf("second sign-in = %d, %v; want %d", again, err, a)
		}
		var name string
		s.db.QueryRowContext(ctx, s.q(`SELECT username FROM users WHERE id = ?`), a).Scan(&name)
		if name != "richard@example.com" {
			t.Fatalf("display name = %q", name)
		}
		// Same subject at another provider, and another subject with the same email, are other people.
		other, _ := s.UpsertOIDCUser(ctx, "https://other.example.com", "sub-1", "richard@example.com", t0)
		twin, _ := s.UpsertOIDCUser(ctx, iss, "sub-2", "richard@example.com", t0)
		if other == a || twin == a || other == twin || other == 0 || twin == 0 {
			t.Fatalf("ids: %d %d %d", a, other, twin)
		}
		if _, err := s.UpsertOIDCUser(ctx, "", "sub-1", "x", t0); err == nil {
			t.Fatal("an empty issuer would make a local account")
		}
	})
}

func TestMigrationLinksSessionsToUsers(t *testing.T) {
	backendsAt(t, 2, func(t *testing.T, s *Store) {
		// Before 0003: a local admin, its session, and an OIDC session keyed only by email.
		exec := func(q string, args ...any) {
			t.Helper()
			if _, err := s.db.ExecContext(ctx, s.q(q), args...); err != nil {
				t.Fatal(err)
			}
		}
		exec(`INSERT INTO users (username, password_hash, created_ms) VALUES ('admin', 'hash', ?)`, t0)
		exec(`INSERT INTO sessions (token_hash, username, created_ms, seen_ms, expires_ms) VALUES ('pw', 'admin', ?, ?, ?)`, t0, t0, t0+100*sec)
		exec(`INSERT INTO sessions (token_hash, username, created_ms, seen_ms, expires_ms) VALUES ('sso', 'richard@example.com', ?, ?, ?)`, t0, t0, t0+100*sec)

		if err := s.migrate(ctx, 0); err != nil {
			t.Fatal(err)
		}
		u, err := s.UserByName(ctx, "admin")
		if err != nil || u.PasswordHash != "hash" {
			t.Fatalf("admin after the migration: %+v %v", u, err)
		}
		if x, err := s.SessionByHash(ctx, "pw", t0); err != nil || x.UserID != u.ID {
			t.Fatalf("password session = %+v, %v; want user %d", x, err, u.ID)
		}
		if x, err := s.SessionByHash(ctx, "sso", t0); err != nil || x.UserID != 0 {
			t.Fatalf("old OIDC session = %+v, %v; want no user", x, err)
		}
		if _, err := s.CreateUser(ctx, "second", "h", t0); err != nil {
			t.Fatalf("ids keep counting after the table rebuild: %v", err)
		}
	})
}

func TestPasskeysAndVerified(t *testing.T) {
	backends(t, func(t *testing.T, s *Store) {
		alice, _ := s.CreateUser(ctx, "alice", "h", t0)
		bob, _ := s.UpsertOIDCUser(ctx, "https://auth.example.com", "bob", "bob@example.com", t0)

		if err := s.CreateSession(ctx, Session{TokenHash: "a", UserID: alice, Username: "alice", ExpiresMS: t0 + 100*sec, VerifiedMS: t0}); err != nil {
			t.Fatal(err)
		}
		if err := s.SetSessionVerified(ctx, "a", t0+5*sec); err != nil {
			t.Fatal(err)
		}
		if x, _ := s.SessionByHash(ctx, "a", t0); x.VerifiedMS != t0+5*sec {
			t.Fatalf("verified_ms = %d", x.VerifiedMS)
		}
		if x, _ := s.SessionByHash(ctx, "a", t0); x.LockEnabled || x.LockMinutes != 0 || x.UnlockedUntilMS != 0 {
			t.Fatalf("lock before any passkey: %+v", x)
		}

		id, err := s.AddPasskey(ctx, Passkey{UserID: alice, CredentialID: []byte{1, 2, 3}, Credential: []byte(`{"a":1}`), Name: "Pixel", CreatedMS: t0})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.AddPasskey(ctx, Passkey{UserID: bob, CredentialID: []byte{1, 2, 3}, Credential: []byte(`{}`), Name: "copy", CreatedMS: t0}); err == nil {
			t.Fatal("a credential id can only be stored once")
		}
		s.AddPasskey(ctx, Passkey{UserID: alice, CredentialID: []byte{4}, Credential: []byte(`{}`), Name: "Mac", CreatedMS: t0})

		if x, _ := s.SessionByHash(ctx, "a", t0); !x.LockEnabled {
			t.Fatal("a user with a passkey is lock-enabled")
		}
		if err := s.SetLockMinutes(ctx, "a", 15, t0+15*60*sec); err != nil {
			t.Fatal(err)
		}
		if x, _ := s.SessionByHash(ctx, "a", t0); x.LockMinutes != 15 || x.UnlockedUntilMS != t0+15*60*sec {
			t.Fatalf("lock minutes: %+v", x)
		}
		if err := s.UnlockSession(ctx, "a", t0+7*sec, t0+99*sec); err != nil {
			t.Fatal(err)
		}
		if err := s.SetSessionUnlocked(ctx, "a", t0+98*sec); err != nil {
			t.Fatal(err)
		}
		if x, _ := s.SessionByHash(ctx, "a", t0); x.VerifiedMS != t0+7*sec || x.UnlockedUntilMS != t0+98*sec {
			t.Fatalf("unlock: %+v", x)
		}
		if err := s.ExtendSessionUnlocked(ctx, "a", 15, t0+10*sec, t0+200*sec); err != nil {
			t.Fatal(err)
		}
		if x, _ := s.SessionByHash(ctx, "a", t0); x.UnlockedUntilMS != t0+200*sec {
			t.Fatalf("extend while unlocked: %+v", x)
		}
		// A ping that read the session before "Lock now" doesn't unlock it again.
		s.SetSessionUnlocked(ctx, "a", 0)
		if err := s.ExtendSessionUnlocked(ctx, "a", 15, t0+11*sec, t0+300*sec); err != nil {
			t.Fatal(err)
		}
		if x, _ := s.SessionByHash(ctx, "a", t0); x.UnlockedUntilMS != 0 {
			t.Fatalf("extend after lock now: %+v", x)
		}
		// Nor one that read the old lock time before it changed.
		s.SetLockMinutes(ctx, "a", 0, 1<<62)
		if err := s.ExtendSessionUnlocked(ctx, "a", 15, t0+12*sec, t0+400*sec); err != nil {
			t.Fatal(err)
		}
		if x, _ := s.SessionByHash(ctx, "a", t0); x.UnlockedUntilMS != 1<<62 {
			t.Fatalf("extend after a lock time change: %+v", x)
		}
		s.UnlockSession(ctx, "a", t0+7*sec, t0+98*sec)
		s.SetLockMinutes(ctx, "a", 15, t0+98*sec)
		if err := s.PasskeyUsed(ctx, id, []byte{1, 2, 3}, []byte(`{"a":2}`), t0+9*sec); err != nil {
			t.Fatal(err)
		}
		// A row id that now belongs to a different credential is left alone.
		if err := s.PasskeyUsed(ctx, id, []byte{4}, []byte(`{"wrong":1}`), t0+10*sec); err != nil {
			t.Fatal(err)
		}
		ps, err := s.Passkeys(ctx, alice)
		if err != nil || len(ps) != 2 || ps[0].Name != "Pixel" || string(ps[0].Credential) != `{"a":2}` || ps[0].LastUsedMS != t0+9*sec || string(ps[0].CredentialID) != "\x01\x02\x03" {
			t.Fatalf("Passkeys = %+v, %v", ps, err)
		}
		if ps, _ := s.Passkeys(ctx, bob); len(ps) != 0 {
			t.Fatalf("bob's passkeys: %+v", ps)
		}
		if err := s.DeletePasskey(ctx, bob, id); !errors.Is(err, ErrNotFound) {
			t.Fatalf("deleting someone else's passkey: %v", err)
		}
		if err := s.DeletePasskey(ctx, alice, id); err != nil {
			t.Fatal(err)
		}
		if ps, _ := s.Passkeys(ctx, alice); len(ps) != 1 || ps[0].Name != "Mac" {
			t.Fatalf("after delete: %+v", ps)
		}
	})
}
