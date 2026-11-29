-- The app lock, per session. A session of a user with passkeys is locked
-- once now >= unlocked_until_ms. Only the app's "present" pings while it's on
-- screen, and unlocking, move unlocked_until_ms forward, by lock_minutes
-- (0: only lock when signing in). Existing sessions start locked.
ALTER TABLE sessions ADD COLUMN unlocked_until_ms INTEGER NOT NULL DEFAULT 0;
ALTER TABLE sessions ADD COLUMN lock_minutes INTEGER NOT NULL DEFAULT 5;
