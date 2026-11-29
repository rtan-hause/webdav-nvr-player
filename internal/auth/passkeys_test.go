package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rtan-hause/webdav-nvr-player/internal/config"
	"github.com/rtan-hause/webdav-nvr-player/internal/store"
)

var testLock = config.AppLock{RPID: "nvr.example.com", Origin: "https://nvr.example.com"}

func passwordRig(t *testing.T) (*rig, string) {
	t.Helper()
	r := newRig(t, Options{Mode: config.AuthPassword, AppLock: testLock})
	pw, err := r.m.Bootstrap(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if code, body := r.do(t, "POST", "/api/login", map[string]string{"username": "admin", "password": pw}); code != 200 {
		t.Fatalf("sign in: %d %s", code, body)
	}
	return r, pw
}

type passkeyList struct {
	Available     bool   `json:"available"`
	Reason        string `json:"reason"`
	VerifiedUntil int64  `json:"verified_until"`
	Passkeys      []struct {
		ID         int64  `json:"id"`
		Name       string `json:"name"`
		LastUsedMS int64  `json:"last_used_ms"`
	} `json:"passkeys"`
}

func (r *rig) passkeys(t *testing.T) passkeyList {
	t.Helper()
	code, body := r.do(t, "GET", "/api/passkeys", nil)
	var out passkeyList
	if code != 200 || json.Unmarshal([]byte(body), &out) != nil {
		t.Fatalf("GET /api/passkeys: %d %s", code, body)
	}
	return out
}

// addPasskey runs the whole registration with k and returns the finish status.
func (r *rig) addPasskey(t *testing.T, k *softKey, name string) (int, string) {
	t.Helper()
	code, body := r.do(t, "POST", "/api/passkeys/begin", map[string]any{})
	if code != 200 {
		return code, body
	}
	return r.do(t, "POST", "/api/passkeys/finish", map[string]any{"name": name, "credential": k.create(body)})
}

// check runs a passkey check with k and returns the finish status.
func (r *rig) check(t *testing.T, k *softKey, verified bool) (int, string) {
	t.Helper()
	code, body := r.do(t, "POST", "/api/unlock/begin", map[string]any{})
	if code != 200 {
		return code, body
	}
	return r.do(t, "POST", "/api/unlock/finish", k.get(body, verified))
}

func TestPasskeysNeedRecentProof(t *testing.T) {
	r, pw := passwordRig(t)
	phone := newSoftKey(t, testLock.Origin)

	// A password sign-in is proof for the next five minutes.
	l := r.passkeys(t)
	if !l.Available || l.VerifiedUntil != r.clk.now().Add(ProofFor).UnixMilli() || len(l.Passkeys) != 0 {
		t.Fatalf("after sign-in: %+v", l)
	}
	r.clk.add(ProofFor + time.Second)
	if code, body := r.addPasskey(t, phone, "Pixel"); code != 403 || !strings.Contains(body, `"code":"verify"`) {
		t.Fatalf("adding a passkey without recent proof: %d %s", code, body)
	}

	// The password again counts as proof.
	if code, _ := r.do(t, "POST", "/api/verify", map[string]string{"password": "wrong"}); code != 400 {
		t.Fatalf("wrong password: %d", code)
	}
	if code, _ := r.do(t, "POST", "/api/verify", map[string]string{"password": pw}); code != 200 {
		t.Fatalf("verify: %d", code)
	}
	if code, body := r.addPasskey(t, phone, "  Pixel  "); code != 200 || !strings.Contains(body, `"name":"Pixel"`) {
		t.Fatalf("add passkey: %d %s", code, body)
	}
	// The same authenticator can't be added twice.
	if code, body := r.do(t, "POST", "/api/passkeys/begin", map[string]any{}); code != 200 || !strings.Contains(body, b64.EncodeToString(phone.id)) {
		t.Fatalf("begin should exclude the existing passkey: %d %s", code, body)
	}
	if code, _ := r.do(t, "POST", "/api/passkeys/finish", map[string]any{"name": "again", "credential": phone.create(mustBegin(t, r))}); code != 409 {
		t.Fatalf("a credential id can only be stored once: %d", code)
	}

	l = r.passkeys(t)
	if len(l.Passkeys) != 1 || l.Passkeys[0].Name != "Pixel" {
		t.Fatalf("passkeys: %+v", l)
	}
	pid := strconv.FormatInt(l.Passkeys[0].ID, 10)
	// This test is about proof, not the lock: lock only at sign-in.
	if code, _ := r.do(t, "PUT", "/api/lock", map[string]int{"minutes": 0}); code != 200 {
		t.Fatalf("lock time: %d", code)
	}

	// Removing needs proof too; a passkey check is proof.
	r.clk.add(ProofFor + time.Second)
	if code, _ := r.do(t, "DELETE", "/api/passkeys/"+pid, nil); code != 403 {
		t.Fatalf("remove without proof: %d", code)
	}
	if code, body := r.check(t, phone, true); code != 200 || !strings.Contains(body, "verified_until") {
		t.Fatalf("passkey check: %d %s", code, body)
	}
	if l := r.passkeys(t); l.Passkeys[0].LastUsedMS != r.clk.now().UnixMilli() {
		t.Fatalf("last used not recorded: %+v", l)
	}
	if code, _ := r.do(t, "DELETE", "/api/passkeys/"+pid, nil); code != 204 {
		t.Fatalf("remove: %d", code)
	}
	if code, _ := r.do(t, "DELETE", "/api/passkeys/"+pid, nil); code != 404 {
		t.Fatalf("remove again: %d", code)
	}
	if code, body := r.check(t, phone, true); code != 409 || !strings.Contains(body, "no_passkeys") {
		t.Fatalf("check with no passkeys: %d %s", code, body)
	}
}

func mustBegin(t *testing.T, r *rig) string {
	t.Helper()
	code, body := r.do(t, "POST", "/api/passkeys/begin", map[string]any{})
	if code != 200 {
		t.Fatalf("begin: %d %s", code, body)
	}
	return body
}

func TestPasskeyCheckRejects(t *testing.T) {
	r, _ := passwordRig(t)
	phone := newSoftKey(t, testLock.Origin)
	if code, body := r.addPasskey(t, phone, "Pixel"); code != 200 {
		t.Fatalf("add: %d %s", code, body)
	}

	// No fingerprint or face (user verification flag missing).
	if code, _ := r.check(t, phone, false); code != 400 {
		t.Fatalf("check without user verification: %d", code)
	}
	// A key that was never registered.
	if code, _ := r.check(t, newSoftKey(t, testLock.Origin), true); code != 400 {
		t.Fatalf("unknown passkey: %d", code)
	}
	// Another site's origin (a phishing page relaying the challenge).
	phish := *phone
	phish.origin = "https://nvr.example.com.evil.example"
	if code, _ := r.check(t, &phish, true); code != 400 {
		t.Fatalf("wrong origin: %d", code)
	}

	// A challenge can be answered once, and only for two minutes.
	_, begin := r.do(t, "POST", "/api/unlock/begin", map[string]any{})
	answer := phone.get(begin, true)
	if code, _ := r.do(t, "POST", "/api/unlock/finish", answer); code != 200 {
		t.Fatalf("check: %d", code)
	}
	if code, _ := r.do(t, "POST", "/api/unlock/finish", answer); code != 400 {
		t.Fatalf("replayed answer: %d", code)
	}
	// Fresh options fetched while a tap is using the last ones (or from a
	// second tab) don't cancel them: each answer finds its own challenge.
	_, first := r.do(t, "POST", "/api/unlock/begin", map[string]any{})
	_, second := r.do(t, "POST", "/api/unlock/begin", map[string]any{})
	if !strings.Contains(first, `"timeout":120000`) {
		t.Fatalf("the browser should be told the challenge lasts 2 minutes: %s", first)
	}
	if code, body := r.do(t, "POST", "/api/unlock/finish", phone.get(first, true)); code != 200 {
		t.Fatalf("answer to the older of two challenges: %d %s", code, body)
	}
	if code, body := r.do(t, "POST", "/api/unlock/finish", phone.get(second, true)); code != 200 {
		t.Fatalf("answer to the newer challenge: %d %s", code, body)
	}

	_, begin = r.do(t, "POST", "/api/unlock/begin", map[string]any{})
	r.clk.add(ceremonyFor + time.Second)
	if code, _ := r.do(t, "POST", "/api/unlock/finish", phone.get(begin, true)); code != 400 {
		t.Fatalf("expired challenge: %d", code)
	}

	// Another user's session can't use this user's passkey.
	other, _ := r.st.CreateUser(context.Background(), "guest", "x", 0)
	r.client.Jar, _ = newJar()
	signInAs(t, r, other, "guest")
	if code, _ := r.check(t, phone, true); code != 409 {
		t.Fatalf("another user's passkey: %d", code)
	}
}

func TestAppLockOff(t *testing.T) {
	r := newRig(t, Options{Mode: config.AuthPassword, AppLock: config.AppLock{Off: "Set PUBLIC_URL to an https address to use app lock."}})
	pw, _ := r.m.Bootstrap(context.Background())
	r.do(t, "POST", "/api/login", map[string]string{"username": "admin", "password": pw})
	if l := r.passkeys(t); l.Available || !strings.Contains(l.Reason, "PUBLIC_URL") {
		t.Fatalf("passkeys with the lock off: %+v", l)
	}
	if code, body := r.do(t, "POST", "/api/passkeys/begin", map[string]any{}); code != 409 || !strings.Contains(body, "lock_off") {
		t.Fatalf("begin with the lock off: %d %s", code, body)
	}
	if code, _ := r.do(t, "POST", "/api/unlock/begin", map[string]any{}); code != 409 {
		t.Fatalf("check with the lock off: %d", code)
	}
}

func newJar() (*cookiejar.Jar, error) { return cookiejar.New(nil) }

// signInAs gives the rig's client a session for userID, as a sign-in would.
func signInAs(t *testing.T, r *rig, userID int64, name string) {
	t.Helper()
	now := r.clk.now().UnixMilli()
	token := "token-" + name
	if err := r.st.CreateSession(context.Background(), store.Session{TokenHash: hashToken(token), UserID: userID, Username: name, CreatedMS: now, SeenMS: now, ExpiresMS: now + 3600_000, VerifiedMS: now}); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(r.srv.URL)
	r.client.Jar.SetCookies(u, []*http.Cookie{{Name: cookieName, Value: token}})
}
