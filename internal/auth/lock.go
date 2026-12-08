package auth

import (
	"net/http"
	"slices"
	"time"

	"github.com/rtan-hause/webdav-nvr-player/internal/httpx"
)

// The app lock. A user with at least one passkey is "lock-enabled", whatever
// the device, so clearing a phone's site data doesn't get around it. Each of
// their sessions is locked once now >= unlocked_until_ms, and while locked
// every protected request gets 401 {"code": "locked"}, video included.
//
// "Away" means the app isn't on screen: only the app's present pings (sent
// every 30 s while it's visible) and unlocking move unlocked_until_ms forward,
// by the session's lock_minutes. Background refreshes and video fetches don't.
//
// A new session starts unlocked when the sign-in itself proved who it is (a
// password, or an OIDC provider that had just asked), and locked when the
// provider signed the user in silently through its own session.
//
// The lock is only enforced while passkeys can be checked (config.AppLock is
// on); otherwise a locked session could never be unlocked.

// DefaultLockMinutes is a new session's lock time.
const DefaultLockMinutes = 5

// LockChoices are the lock times offered in Settings; 0 locks only at sign-in.
var LockChoices = []int{1, 5, 15, 60, 480, 0}

// unlockedForGood stands in for "never locks" with lock_minutes 0.
const unlockedForGood = int64(1) << 62

// openWhileLocked are the protected endpoints a locked session can still
// use. GET /api/auth, POST /api/login and POST /api/logout need no session at
// all, and the OIDC sign-in is outside /api/.
var openWhileLocked = map[string]bool{
	"POST /api/unlock/begin":  true,
	"POST /api/unlock/finish": true,
}

// unlockedUntil is when a session with this lock time locks, starting now.
func unlockedUntil(minutes int, now time.Time) int64 {
	if minutes == 0 {
		return unlockedForGood
	}
	return now.Add(time.Duration(minutes) * time.Minute).UnixMilli()
}

func (m *Manager) locked(id identity) bool {
	return m.wa != nil && id.lockEnabled && m.now().UnixMilli() >= id.unlockedUntil
}

func (m *Manager) lockRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/present", m.present)
	mux.HandleFunc("PUT /api/lock", m.setLock)
	mux.HandleFunc("POST /api/lock/now", m.lockNow)
}

// present: the app is on screen, so keep it unlocked for another lock time.
func (m *Manager) present(w http.ResponseWriter, r *http.Request) {
	id := identityOf(r)
	if id.lockEnabled && id.lockMinutes > 0 {
		// Conditional: "Lock now" or a new lock time may have landed since
		// Protect read the session, and this mustn't undo it.
		now := m.now()
		if err := m.opts.Store.ExtendSessionUnlocked(r.Context(), id.tokenHash, id.lockMinutes, now.UnixMilli(), unlockedUntil(id.lockMinutes, now)); err != nil {
			httpx.Error(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// setLock changes this session's lock time. Locked sessions never get here.
func (m *Manager) setLock(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Minutes int `json:"minutes"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if !slices.Contains(LockChoices, body.Minutes) {
		httpx.Error(w, http.StatusBadRequest, "Pick one of the lock times offered.")
		return
	}
	if err := m.opts.Store.SetLockMinutes(r.Context(), identityOf(r).tokenHash, body.Minutes, unlockedUntil(body.Minutes, m.now())); err != nil {
		httpx.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]int{"lock_minutes": body.Minutes})
}

func (m *Manager) lockNow(w http.ResponseWriter, r *http.Request) {
	id := identityOf(r)
	if m.lockOff(w) {
		return
	}
	if !id.lockEnabled {
		httpx.ErrorCode(w, http.StatusConflict, "no_passkeys", "Set up fingerprint unlock first.")
		return
	}
	if err := m.opts.Store.SetSessionUnlocked(r.Context(), id.tokenHash, 0); err != nil {
		httpx.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
