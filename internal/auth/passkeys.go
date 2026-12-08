package auth

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"golang.org/x/crypto/bcrypt"

	"github.com/rtan-hause/webdav-nvr-player/internal/config"
	"github.com/rtan-hause/webdav-nvr-player/internal/httpx"
	"github.com/rtan-hause/webdav-nvr-player/internal/store"
)

// Passkeys for the app lock. Every check asks the device for its fingerprint,
// face or PIN (user verification "required"). The passkey domain and origin
// come from PUBLIC_URL (config.AppLock).
//
// Adding or removing a passkey needs proof of who's using the session from
// the last few minutes (sessions.verified_ms): a password sign-in or check, a
// passkey check, or an OIDC sign-in where the provider had just asked.

const (
	// ProofFor is how recent that proof must be to add or remove a passkey.
	ProofFor = 5 * time.Minute
	// freshSignIn: an OIDC sign-in is proof when the provider checked the user this recently (auth_time).
	freshSignIn = 2 * time.Minute
	// ceremonyFor is how long a WebAuthn challenge can be answered. The
	// browser is told the same, so its prompt closes when the challenge does.
	ceremonyFor = 2 * time.Minute
	// maxCeremonies is how many open challenges a session keeps per kind: the
	// web app fetches fresh options every 90 s while a tap may still be using
	// the last ones, and two tabs can share a session.
	maxCeremonies = 4

	maxPasskeyName = 60
)

func newWebAuthn(lock config.AppLock) *webauthn.WebAuthn {
	if !lock.On() {
		return nil
	}
	timeout := webauthn.TimeoutConfig{Timeout: ceremonyFor, TimeoutUVD: ceremonyFor}
	wa, err := webauthn.New(&webauthn.Config{
		RPID: lock.RPID, RPDisplayName: "NVR", RPOrigins: []string{lock.Origin},
		Timeouts: webauthn.TimeoutsConfig{Login: timeout, Registration: timeout},
	})
	if err != nil {
		// RPID and Origin were checked in config, so this is a programming error.
		slog.Error("app lock turned off: passkey setup failed", "err", err)
		return nil
	}
	return wa
}

// ---------- challenges ----------

// ceremonies keeps WebAuthn challenges between begin and finish, in memory.
// Every ceremony belongs to a signed-in session, so they're keyed by it (and
// the kind, "register" or "check"); a restart just means trying again. This
// needs one replica (the chart runs one).
type ceremonies struct {
	mu sync.Mutex
	m  map[string][]ceremony // oldest first, at most maxCeremonies
}

type ceremony struct {
	data    webauthn.SessionData
	expires time.Time
}

func (c *ceremonies) put(key, kind string, data webauthn.SessionData, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string][]ceremony{}
	}
	for k, list := range c.m {
		live := list[:0]
		for _, v := range list {
			if !now.After(v.expires) {
				live = append(live, v)
			}
		}
		if len(live) == 0 {
			delete(c.m, k)
		} else {
			c.m[k] = live
		}
	}
	list := append(c.m[key+"|"+kind], ceremony{data: data, expires: now.Add(ceremonyFor)})
	if len(list) > maxCeremonies {
		list = list[len(list)-maxCeremonies:]
	}
	c.m[key+"|"+kind] = list
}

// take returns the open challenge that an answer was made for, once; a second
// finish with it fails.
func (c *ceremonies) take(key, kind, challenge string, now time.Time) (webauthn.SessionData, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	list := c.m[key+"|"+kind]
	for i, v := range list {
		if v.data.Challenge != challenge {
			continue
		}
		list = append(list[:i:i], list[i+1:]...)
		if len(list) == 0 {
			delete(c.m, key+"|"+kind)
		} else {
			c.m[key+"|"+kind] = list
		}
		return v.data, !now.After(v.expires)
	}
	return webauthn.SessionData{}, false
}

// ---------- the user, as the WebAuthn library sees them ----------

type passkeyUser struct {
	id    int64
	name  string
	keys  []store.Passkey
	creds []webauthn.Credential
}

// WebAuthnID is the user handle: the users row id. It's opaque and contains
// nothing personal.
func (u *passkeyUser) WebAuthnID() []byte {
	return binary.BigEndian.AppendUint64(nil, uint64(u.id))
}
func (u *passkeyUser) WebAuthnName() string                       { return u.name }
func (u *passkeyUser) WebAuthnDisplayName() string                { return u.name }
func (u *passkeyUser) WebAuthnCredentials() []webauthn.Credential { return u.creds }

func (m *Manager) passkeyUser(r *http.Request, id identity) (*passkeyUser, error) {
	keys, err := m.opts.Store.Passkeys(r.Context(), id.userID)
	if err != nil {
		return nil, err
	}
	u := &passkeyUser{id: id.userID, name: id.user, keys: keys}
	for _, k := range keys {
		var c webauthn.Credential
		if err := json.Unmarshal(k.Credential, &c); err != nil {
			return nil, err
		}
		u.creds = append(u.creds, c)
	}
	return u, nil
}

// ---------- endpoints ----------

func (m *Manager) passkeyRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/passkeys", m.listPasskeys)
	mux.HandleFunc("POST /api/passkeys/begin", m.registerBegin)
	mux.HandleFunc("POST /api/passkeys/finish", m.registerFinish)
	mux.HandleFunc("DELETE /api/passkeys/{id}", m.deletePasskey)
	mux.HandleFunc("POST /api/unlock/begin", m.checkBegin)
	mux.HandleFunc("POST /api/unlock/finish", m.checkFinish)
	mux.HandleFunc("POST /api/verify", m.verifyPassword)
}

func identityOf(r *http.Request) identity {
	id, _ := r.Context().Value(ctxKey{}).(identity)
	return id
}

// verifiedUntil is when the session's proof of identity stops counting for
// adding and removing passkeys (0: no proof).
func (m *Manager) verifiedUntil(id identity) int64 {
	if id.verifiedMS == 0 {
		return 0
	}
	return id.verifiedMS + ProofFor.Milliseconds()
}

// needsProof answers 403 {"code": "verify"} unless the session proved who's
// using it in the last ProofFor.
func (m *Manager) needsProof(w http.ResponseWriter, id identity) bool {
	if m.now().UnixMilli() < m.verifiedUntil(id) {
		return false
	}
	httpx.ErrorCode(w, http.StatusForbidden, "verify", "Confirm it’s you first.")
	return true
}

// lockOff answers 409 when passkeys can't be used on this server.
func (m *Manager) lockOff(w http.ResponseWriter) bool {
	if m.wa != nil {
		return false
	}
	httpx.ErrorCode(w, http.StatusConflict, "lock_off", m.opts.AppLock.Off)
	return true
}

type passkeyJSON struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	CreatedMS  int64  `json:"created_ms"`
	LastUsedMS int64  `json:"last_used_ms"`
}

type passkeysJSON struct {
	Available     bool          `json:"available"`
	Reason        string        `json:"reason,omitempty"` // why not available
	VerifiedUntil int64         `json:"verified_until"`   // Unix ms; adding and removing passkeys works until then
	Passkeys      []passkeyJSON `json:"passkeys"`
}

func (m *Manager) listPasskeys(w http.ResponseWriter, r *http.Request) {
	id := identityOf(r)
	keys, err := m.opts.Store.Passkeys(r.Context(), id.userID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := passkeysJSON{Available: m.wa != nil, Reason: m.opts.AppLock.Off, VerifiedUntil: m.verifiedUntil(id), Passkeys: []passkeyJSON{}}
	for _, k := range keys {
		out.Passkeys = append(out.Passkeys, passkeyJSON{ID: k.ID, Name: k.Name, CreatedMS: k.CreatedMS, LastUsedMS: k.LastUsedMS})
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, out)
}

func (m *Manager) registerBegin(w http.ResponseWriter, r *http.Request) {
	id := identityOf(r)
	if m.lockOff(w) || m.needsProof(w, id) {
		return
	}
	u, err := m.passkeyUser(r, id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	exclude := make([]protocol.CredentialDescriptor, 0, len(u.creds))
	for _, c := range u.creds {
		exclude = append(exclude, c.Descriptor())
	}
	creation, data, err := m.wa.BeginRegistration(u,
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			// Discoverable where the device can, so passkey sign-in can use them later.
			ResidentKey:      protocol.ResidentKeyRequirementPreferred,
			UserVerification: protocol.VerificationRequired,
		}),
		webauthn.WithExclusions(exclude),
		webauthn.WithConveyancePreference(protocol.PreferNoAttestation),
	)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	m.cer.put(id.tokenHash, "register", *data, m.now())
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, creation)
}

func (m *Manager) registerFinish(w http.ResponseWriter, r *http.Request) {
	id := identityOf(r)
	if m.lockOff(w) || m.needsProof(w, id) {
		return
	}
	var body struct {
		Name       string          `json:"name"`
		Credential json.RawMessage `json:"credential"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(body.Credential)
	if err != nil {
		slog.Warn("passkey registration unreadable", "user", id.user, "err", err)
		httpx.Error(w, http.StatusBadRequest, "The passkey couldn’t be read. Try again.")
		return
	}
	data, ok := m.cer.take(id.tokenHash, "register", parsed.Response.CollectedClientData.Challenge, m.now())
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "That took too long. Try again.")
		return
	}
	u, err := m.passkeyUser(r, id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	cred, err := m.wa.CreateCredential(u, data, parsed)
	if err != nil {
		slog.Warn("passkey registration rejected", "user", id.user, "err", err)
		httpx.Error(w, http.StatusBadRequest, "The passkey wasn’t accepted. Try again.")
		return
	}
	for _, c := range u.creds {
		if bytes.Equal(c.ID, cred.ID) {
			httpx.Error(w, http.StatusConflict, "This passkey is already set up.")
			return
		}
	}
	raw, err := json.Marshal(cred)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		name = "Passkey"
	}
	if r := []rune(name); len(r) > maxPasskeyName {
		name = string(r[:maxPasskeyName])
	}
	now := m.now().UnixMilli()
	pid, err := m.opts.Store.AddPasskey(r.Context(), store.Passkey{UserID: id.userID, CredentialID: cred.ID, Credential: raw, Name: name, CreatedMS: now})
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	// This session just proved who it is; don't lock it the moment its user becomes lock-enabled.
	if err := m.opts.Store.SetSessionUnlocked(r.Context(), id.tokenHash, unlockedUntil(id.lockMinutes, m.now())); err != nil {
		slog.Warn("unlocking after adding a passkey failed", "err", err)
	}
	slog.Info("passkey added", "user", id.user, "name", name)
	httpx.JSON(w, http.StatusOK, passkeyJSON{ID: pid, Name: name, CreatedMS: now})
}

func (m *Manager) deletePasskey(w http.ResponseWriter, r *http.Request) {
	id := identityOf(r)
	if m.needsProof(w, id) {
		return
	}
	pid, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "no such passkey")
		return
	}
	err = m.opts.Store.DeletePasskey(r.Context(), id.userID, pid)
	switch {
	case errors.Is(err, store.ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "no such passkey")
	case err != nil:
		httpx.Error(w, http.StatusInternalServerError, err.Error())
	default:
		slog.Info("passkey removed", "user", id.user, "id", pid)
		w.WriteHeader(http.StatusNoContent)
	}
}

// checkBegin starts a passkey check against the signed-in user's passkeys.
func (m *Manager) checkBegin(w http.ResponseWriter, r *http.Request) {
	id := identityOf(r)
	if m.lockOff(w) {
		return
	}
	u, err := m.passkeyUser(r, id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	if len(u.creds) == 0 {
		httpx.ErrorCode(w, http.StatusConflict, "no_passkeys", "There are no passkeys set up for this account.")
		return
	}
	assertion, data, err := m.wa.BeginLogin(u, webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	m.cer.put(id.tokenHash, "check", *data, m.now())
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, assertion)
}

// checkFinish verifies the passkey check and records the proof on the session.
func (m *Manager) checkFinish(w http.ResponseWriter, r *http.Request) {
	id := identityOf(r)
	if m.lockOff(w) {
		return
	}
	key := clientIP(r) + "|passkey|" + strconv.FormatInt(id.userID, 10)
	now := m.now()
	if !m.limit.allowed(key, now) {
		httpx.Error(w, http.StatusTooManyRequests, "Too many failed tries. Wait 15 minutes and try again.")
		return
	}
	b, err := readBody(w, r)
	if err != nil {
		return
	}
	now = m.now() // the challenge must still be open when the answer has arrived
	parsed, err := protocol.ParseCredentialRequestResponseBytes(b)
	if err != nil {
		m.limit.fail(key, now)
		httpx.Error(w, http.StatusBadRequest, "The passkey answer couldn’t be read. Try again.")
		return
	}
	data, ok := m.cer.take(id.tokenHash, "check", parsed.Response.CollectedClientData.Challenge, now)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "That took too long. Try again.")
		return
	}
	u, err := m.passkeyUser(r, id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	cred, err := m.wa.ValidateLogin(u, data, parsed)
	if err != nil {
		m.limit.fail(key, now)
		slog.Warn("passkey check failed", "user", id.user, "ip", clientIP(r), "err", err)
		// 400, not 401: the web app treats any 401 as "signed out".
		httpx.Error(w, http.StatusBadRequest, "That passkey wasn’t accepted.")
		return
	}
	m.limit.reset(key)
	for i, c := range u.creds {
		if !bytes.Equal(c.ID, cred.ID) {
			continue
		}
		if raw, err := json.Marshal(cred); err == nil {
			if err := m.opts.Store.PasskeyUsed(r.Context(), u.keys[i].ID, cred.ID, raw, now.UnixMilli()); err != nil {
				slog.Warn("saving passkey use failed", "err", err)
			}
		}
	}
	// A passkey check is proof of who it is, and unlocks the app lock.
	if err := m.opts.Store.UnlockSession(r.Context(), id.tokenHash, now.UnixMilli(), unlockedUntil(id.lockMinutes, now)); err != nil {
		httpx.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	slog.Info("unlocked with a passkey", "user", id.user)
	httpx.JSON(w, http.StatusOK, map[string]int64{"verified_until": now.Add(ProofFor).UnixMilli()})
}

// verifyPassword is the password-mode proof: the signed-in user's password again.
func (m *Manager) verifyPassword(w http.ResponseWriter, r *http.Request) {
	if m.opts.Mode != config.AuthPassword {
		httpx.Error(w, http.StatusNotFound, "passwords are managed by your sign-in provider")
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	id := identityOf(r)
	u, err := m.opts.Store.UserByName(r.Context(), id.user)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	key := clientIP(r) + "|" + strings.ToLower(u.Username)
	now := m.now()
	if !m.limit.allowed(key, now) {
		httpx.Error(w, http.StatusTooManyRequests, "Too many wrong passwords. Wait 15 minutes and try again.")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(body.Password)) != nil {
		m.limit.fail(key, now)
		httpx.Error(w, http.StatusBadRequest, "That password isn’t right.")
		return
	}
	m.limit.reset(key)
	if err := m.opts.Store.SetSessionVerified(r.Context(), id.tokenHash, now.UnixMilli()); err != nil {
		httpx.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]int64{"verified_until": now.Add(ProofFor).UnixMilli()})
}

// readBody reads a small JSON body as bytes (the WebAuthn parser wants them).
func readBody(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		httpx.Error(w, http.StatusUnsupportedMediaType, "send JSON")
		return nil, errors.New("not JSON")
	}
	var raw json.RawMessage
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&raw); err != nil {
		httpx.Error(w, http.StatusBadRequest, "couldn’t read the request")
		return nil, err
	}
	return raw, nil
}
