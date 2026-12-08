package auth

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/rtan-hause/webdav-nvr-player/internal/config"
)

type lockStatus struct {
	SignedIn    bool `json:"signed_in"`
	LockEnabled bool `json:"lock_enabled"`
	Locked      bool `json:"locked"`
	LockMinutes int  `json:"lock_minutes"`
}

func (r *rig) lock(t *testing.T) lockStatus {
	t.Helper()
	_, body := r.do(t, "GET", "/api/auth", nil)
	var s lockStatus
	if err := json.Unmarshal([]byte(body), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

// clips is a protected request: 200, 401 "locked", or 401 "sign in".
func (r *rig) clips(t *testing.T) string {
	t.Helper()
	code, body := r.do(t, "GET", "/api/clips", nil)
	switch {
	case code == 200:
		return "ok"
	case code == 401 && strings.Contains(body, `"code":"locked"`):
		return "locked"
	case code == 401:
		return "signed out"
	}
	t.Fatalf("clips: %d %s", code, body)
	return ""
}

func TestLockRules(t *testing.T) {
	r, _ := passwordRig(t)
	phone := newSoftKey(t, testLock.Origin)

	// No passkey yet: never locked, and the status says nothing about a lock.
	r.clk.add(time.Hour)
	if got := r.clips(t); got != "ok" {
		t.Fatalf("without a passkey: %s", got)
	}
	if s := r.lock(t); s.LockEnabled {
		t.Fatalf("status without a passkey: %+v", s)
	}
	r.do(t, "POST", "/api/verify", map[string]string{"password": mustPassword(t, r)})
	if code, body := r.addPasskey(t, phone, "Pixel"); code != 200 {
		t.Fatalf("add: %d %s", code, body)
	}
	if s := r.lock(t); !s.LockEnabled || s.Locked || s.LockMinutes != DefaultLockMinutes {
		t.Fatalf("after adding a passkey, this session stays unlocked: %+v", s)
	}

	// Background requests don't keep it unlocked; only being away for the lock time matters.
	r.clk.add(4 * time.Minute)
	if got := r.clips(t); got != "ok" {
		t.Fatalf("4 min: %s", got)
	}
	r.clk.add(time.Minute + time.Second)
	if got := r.clips(t); got != "locked" {
		t.Fatalf("5 min with no present pings: %s", got)
	}
	if s := r.lock(t); !s.Locked {
		t.Fatalf("status while locked: %+v", s)
	}
	// Locked: no pings, no settings, no passkey list; unlocking still works.
	for _, req := range [][2]string{{"POST", "/api/present"}, {"GET", "/api/passkeys"}, {"PUT", "/api/lock"}, {"GET", "/api/settings"}} {
		if code, body := r.do(t, req[0], req[1], map[string]int{"minutes": 0}); code != 401 || !strings.Contains(body, "locked") {
			t.Fatalf("%s %s while locked: %d %s", req[0], req[1], code, body)
		}
	}
	if code, body := r.check(t, phone, true); code != 200 {
		t.Fatalf("unlock: %d %s", code, body)
	}
	if got := r.clips(t); got != "ok" {
		t.Fatalf("after unlocking: %s", got)
	}

	// Present pings while the app is on screen keep it unlocked.
	for range 4 {
		r.clk.add(4 * time.Minute)
		if code, _ := r.do(t, "POST", "/api/present", map[string]any{}); code != 204 {
			t.Fatalf("present: %d", code)
		}
	}
	if got := r.clips(t); got != "ok" {
		t.Fatalf("16 min of pings: %s", got)
	}
	r.clk.add(DefaultLockMinutes * time.Minute)
	if got := r.clips(t); got != "locked" {
		t.Fatalf("away after the pings: %s", got)
	}
	r.check(t, phone, true)

	// The lock time is per session and can only be one of the choices.
	if code, _ := r.do(t, "PUT", "/api/lock", map[string]int{"minutes": 7}); code != 400 {
		t.Fatalf("lock time 7: %d", code)
	}
	r.do(t, "PUT", "/api/lock", map[string]int{"minutes": 1})
	r.clk.add(61 * time.Second)
	if got := r.clips(t); got != "locked" {
		t.Fatalf("1 min lock time: %s", got)
	}
	r.check(t, phone, true)
	if s := r.lock(t); s.LockMinutes != 1 {
		t.Fatalf("unlocking keeps the lock time: %+v", s)
	}

	// "Only when signing in" never locks once unlocked; "Lock now" still does.
	r.do(t, "PUT", "/api/lock", map[string]int{"minutes": 0})
	r.clk.add(48 * time.Hour)
	if got := r.clips(t); got != "ok" {
		t.Fatalf("only when signing in: %s", got)
	}
	if code, _ := r.do(t, "POST", "/api/lock/now", map[string]any{}); code != 204 {
		t.Fatalf("lock now: %d", code)
	}
	if got := r.clips(t); got != "locked" {
		t.Fatalf("after lock now: %s", got)
	}

	// Signing out works while locked.
	if code, _ := r.do(t, "POST", "/api/logout", map[string]any{}); code != 204 {
		t.Fatalf("logout while locked: %d", code)
	}
	if got := r.clips(t); got != "signed out" {
		t.Fatalf("after logout: %s", got)
	}
}

func mustPassword(t *testing.T, r *rig) string {
	t.Helper()
	pw, err := ResetPassword(context.Background(), r.st, AdminUser, r.clk.now())
	if err != nil {
		t.Fatal(err)
	}
	// ResetPassword signs everyone out; sign back in.
	if code, _ := r.do(t, "POST", "/api/login", map[string]string{"username": "admin", "password": pw}); code != 200 {
		t.Fatal("sign in after reset")
	}
	return pw
}

func TestNewSessionsAndTheLock(t *testing.T) {
	r, pw := passwordRig(t)
	phone := newSoftKey(t, testLock.Origin)
	r.addPasskey(t, phone, "Pixel")
	r.do(t, "PUT", "/api/lock", map[string]int{"minutes": 0})

	// Clearing the phone's site data and signing in with the password: the
	// password is proof, so it starts unlocked, with the default lock time.
	r.client.Jar, _ = newJar()
	r.do(t, "POST", "/api/login", map[string]string{"username": "admin", "password": pw})
	if s := r.lock(t); !s.LockEnabled || s.Locked || s.LockMinutes != DefaultLockMinutes {
		t.Fatalf("new password session: %+v", s)
	}

	// A session that hasn't unlocked yet (as after a silent OIDC sign-in) is locked.
	other, _ := r.st.UserByName(context.Background(), "admin")
	r.client.Jar, _ = newJar()
	signInAs(t, r, other.ID, "admin")
	if got := r.clips(t); got != "locked" {
		t.Fatalf("session that never unlocked: %s", got)
	}

	// With the lock off on the server (PUBLIC_URL changed), nothing locks:
	// there would be no way to unlock.
	r.m.wa = nil
	if got := r.clips(t); got != "ok" {
		t.Fatalf("lock off: %s", got)
	}
	if s := r.lock(t); s.LockEnabled {
		t.Fatalf("status with the lock off: %+v", s)
	}
}

func TestOIDCSessionsAndTheLock(t *testing.T) {
	idp := newFakeIDP(t, "nvr")
	r := newRig(t, Options{Mode: config.AuthOIDC, AppLock: testLock, OIDC: config.OIDC{Issuer: idp.srv.URL, ClientID: "nvr", ClientSecret: "s", Scopes: []string{"openid"}}})
	r.m.now = time.Now
	phone := newSoftKey(t, testLock.Origin)

	// First sign-in on the phone: the provider asked, so it's proof; add a passkey.
	idp.authTime = time.Now()
	_, cb := oidcLogin(t, r, idp, "next=/")
	r.get(t, cb)
	if code, body := r.addPasskey(t, phone, "Pixel"); code != 200 {
		t.Fatalf("add: %d %s", code, body)
	}

	// Site data cleared, then single sign-on through the provider's own
	// session: signed in, but locked.
	idp.authTime = time.Now().Add(-time.Hour)
	r.client.Jar, _ = newJar()
	_, cb = oidcLogin(t, r, idp, "next=/")
	r.get(t, cb)
	if s := r.lock(t); !s.SignedIn || !s.Locked {
		t.Fatalf("silent sign-in of a lock-enabled user: %+v", s)
	}
	if got := r.clips(t); got != "locked" {
		t.Fatalf("silent sign-in: %s", got)
	}

	// "Sign in again" from the Unlock screen: sign out, then the provider
	// must ask again. One that doesn't is refused.
	r.do(t, "POST", "/api/logout", map[string]any{})
	_, cb = oidcLogin(t, r, idp, "reauth=1&next="+url.QueryEscape("/?cam=1"))
	if loc := r.get(t, cb); !strings.HasPrefix(loc, "/?auth_error=") {
		t.Fatalf("provider ignored prompt=login: %q", loc)
	}
	idp.authTime = time.Now()
	_, cb = oidcLogin(t, r, idp, "reauth=1&next="+url.QueryEscape("/?cam=1"))
	if loc := r.get(t, cb); loc != "/?cam=1" {
		t.Fatalf("reauth: %q", loc)
	}
	if got := r.clips(t); got != "ok" {
		t.Fatalf("after signing in again: %s", got)
	}
}
