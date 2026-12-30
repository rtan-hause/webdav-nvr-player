package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"golang.org/x/crypto/bcrypt"

	"github.com/rtan-hause/webdav-nvr-player/internal/config"
	"github.com/rtan-hause/webdav-nvr-player/internal/store"
)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

type rig struct {
	m      *Manager
	st     *store.Store
	clk    *clock
	srv    *httptest.Server
	client *http.Client // keeps cookies, doesn't follow redirects
}

// newRig serves the auth routes plus /api/clips (needs a session), /api/ingest
// (open) and / (the web UI) behind Protect.
func newRig(t *testing.T, opts Options) *rig {
	t.Helper()
	st, err := store.Open(context.Background(), "", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	// Starts at the real time: the client's cookie jar checks a cookie's expiry
	// against the real clock, so a fixed date stops working once its sessions
	// would have expired. Tests only move it forward.
	clk := &clock{t: time.Now().UTC().Truncate(time.Second)}
	opts.Store, opts.Now = st, clk.now
	r := &rig{st: st, clk: clk}
	mux := http.NewServeMux()
	r.srv = httptest.NewServer(nil)
	t.Cleanup(r.srv.Close)
	if opts.PublicURL == "" {
		opts.PublicURL = r.srv.URL
	}
	r.m = New(opts)
	r.m.Routes(mux)
	mux.HandleFunc("GET /api/clips", func(w http.ResponseWriter, req *http.Request) { io.WriteString(w, "clips for "+User(req.Context())) })
	mux.HandleFunc("POST /api/ingest", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusAccepted) })
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "<html>app</html>") })
	r.srv.Config.Handler = r.m.Protect(mux)
	jar, _ := cookiejar.New(nil)
	r.client = &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return r
}

func (r *rig) do(t *testing.T, method, path string, body any) (int, string) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = strings.NewReader(string(b))
	}
	req, _ := http.NewRequest(method, r.srv.URL+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := r.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

// Hashing at full strength takes seconds under the race detector.
func TestMain(m *testing.M) {
	bcryptCost = bcrypt.MinCost
	os.Exit(m.Run())
}

func TestPasswordSignIn(t *testing.T) {
	r := newRig(t, Options{Mode: config.AuthPassword})
	pw, err := r.m.Bootstrap(context.Background())
	if err != nil || len(pw) != 19 {
		t.Fatalf("Bootstrap = %q, %v", pw, err)
	}
	if again, _ := r.m.Bootstrap(context.Background()); again != "" {
		t.Fatal("Bootstrap must only create the admin once")
	}

	// Open without a session: version-free paths, the web UI, the webhook, the auth status.
	if code, _ := r.do(t, "GET", "/api/clips", nil); code != 401 {
		t.Fatalf("clips without a session: %d", code)
	}
	if code, body := r.do(t, "GET", "/", nil); code != 200 || !strings.Contains(body, "app") {
		t.Fatalf("web UI: %d", code)
	}
	if code, _ := r.do(t, "POST", "/api/ingest", nil); code != 202 {
		t.Fatalf("webhook must stay reachable (it has its own secret): %d", code)
	}
	if code, body := r.do(t, "GET", "/api/auth", nil); code != 200 || !strings.Contains(body, `"signed_in":false`) || !strings.Contains(body, `"mode":"password"`) {
		t.Fatalf("auth status: %d %s", code, body)
	}

	if code, _ := r.do(t, "POST", "/api/login", map[string]string{"username": "admin", "password": "nope"}); code != 401 {
		t.Fatalf("wrong password: %d", code)
	}
	if code, _ := r.do(t, "POST", "/api/login", map[string]string{"username": "ghost", "password": pw}); code != 401 {
		t.Fatalf("unknown user: %d", code)
	}
	if code, body := r.do(t, "POST", "/api/login", map[string]string{"username": "admin", "password": pw}); code != 200 {
		t.Fatalf("right password: %d %s", code, body)
	}
	if code, body := r.do(t, "GET", "/api/clips", nil); code != 200 || body != "clips for admin" {
		t.Fatalf("clips with a session: %d %q", code, body)
	}
	if _, body := r.do(t, "GET", "/api/auth", nil); !strings.Contains(body, `"user":"admin"`) {
		t.Fatalf("auth status after sign-in: %s", body)
	}

	if code, _ := r.do(t, "POST", "/api/logout", nil); code != 204 {
		t.Fatalf("logout: %d", code)
	}
	if code, _ := r.do(t, "GET", "/api/clips", nil); code != 401 {
		t.Fatalf("clips after sign-out: %d", code)
	}
}

func TestSessionsSlideAndExpire(t *testing.T) {
	r := newRig(t, Options{Mode: config.AuthPassword})
	pw, _ := r.m.Bootstrap(context.Background())
	r.do(t, "POST", "/api/login", map[string]string{"username": "admin", "password": pw})

	r.clk.add(29 * 24 * time.Hour)
	if code, _ := r.do(t, "GET", "/api/clips", nil); code != 200 {
		t.Fatalf("day 29: %d", code)
	}
	// That use pushed the expiry 30 days past day 29.
	r.clk.add(20 * 24 * time.Hour)
	if code, _ := r.do(t, "GET", "/api/clips", nil); code != 200 {
		t.Fatalf("20 days after last use: %d", code)
	}
	r.clk.add(31 * 24 * time.Hour)
	if code, _ := r.do(t, "GET", "/api/clips", nil); code != 401 {
		t.Fatalf("31 days idle must sign out: %d", code)
	}

	// A shorter session length from Settings applies to new and touched sessions.
	r.do(t, "POST", "/api/login", map[string]string{"username": "admin", "password": pw})
	if code, body := r.do(t, "PUT", "/api/settings", map[string]int{"session_days": 2}); code != 200 || !strings.Contains(body, `"session_days":2`) {
		t.Fatalf("set session length: %d %s", code, body)
	}
	r.clk.add(time.Hour)
	r.do(t, "GET", "/api/clips", nil) // touch: expiry is now 2 days out
	r.clk.add(3 * 24 * time.Hour)
	if code, _ := r.do(t, "GET", "/api/clips", nil); code != 401 {
		t.Fatalf("session should have expired after 2 idle days: %d", code)
	}
}

func TestSettingsAndPassword(t *testing.T) {
	r := newRig(t, Options{Mode: config.AuthPassword})
	pw, _ := r.m.Bootstrap(context.Background())
	r.do(t, "POST", "/api/login", map[string]string{"username": "admin", "password": pw})

	if _, body := r.do(t, "GET", "/api/settings", nil); !strings.Contains(body, `"session_days":30`) {
		t.Fatalf("default settings: %s", body)
	}
	for _, d := range []int{0, 366} {
		if code, _ := r.do(t, "PUT", "/api/settings", map[string]int{"session_days": d}); code != 400 {
			t.Fatalf("session_days %d: %d", d, code)
		}
	}
	// A plain form post (what another site could make a browser send) is refused.
	req, _ := http.NewRequest("PUT", r.srv.URL+"/api/settings", strings.NewReader("session_days=1"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if resp, _ := r.client.Do(req); resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("form post: %d", resp.StatusCode)
	}

	// A second browser, to check it gets signed out by the password change.
	other := &rig{srv: r.srv, client: &http.Client{CheckRedirect: r.client.CheckRedirect}}
	other.client.Jar, _ = cookiejar.New(nil)
	other.do(t, "POST", "/api/login", map[string]string{"username": "admin", "password": pw})

	if code, _ := r.do(t, "POST", "/api/password", map[string]string{"current": "wrong", "new": "a long new password"}); code != 400 {
		t.Fatalf("wrong current password: %d", code)
	}
	if code, _ := r.do(t, "POST", "/api/password", map[string]string{"current": pw, "new": "short"}); code != 400 {
		t.Fatalf("short password: %d", code)
	}
	if code, body := r.do(t, "POST", "/api/password", map[string]string{"current": pw, "new": "a long new password"}); code != 204 {
		t.Fatalf("change password: %d %s", code, body)
	}
	if code, _ := r.do(t, "GET", "/api/clips", nil); code != 200 {
		t.Fatalf("this browser must stay signed in: %d", code)
	}
	if code, _ := other.do(t, "GET", "/api/clips", nil); code != 401 {
		t.Fatalf("other browsers must be signed out: %d", code)
	}
	r.do(t, "POST", "/api/logout", nil)
	if code, _ := r.do(t, "POST", "/api/login", map[string]string{"username": "admin", "password": "a long new password"}); code != 200 {
		t.Fatalf("sign in with the new password: %d", code)
	}

	// Sign out everywhere else.
	other.do(t, "POST", "/api/login", map[string]string{"username": "admin", "password": "a long new password"})
	if code, body := r.do(t, "POST", "/api/sessions/sign-out-others", nil); code != 200 || !strings.Contains(body, `"signed_out":1`) {
		t.Fatalf("sign out others: %d %s", code, body)
	}
	if code, _ := other.do(t, "GET", "/api/clips", nil); code != 401 {
		t.Fatalf("other browser after sign-out-others: %d", code)
	}
}

func TestSignOutOthersOnlyEndsYourOwnSessions(t *testing.T) {
	r := newRig(t, Options{Mode: config.AuthPassword})
	ctx := context.Background()
	browser := func(userID int64, name, device string) *rig {
		b := &rig{srv: r.srv, st: r.st, clk: r.clk, client: &http.Client{CheckRedirect: r.client.CheckRedirect}}
		b.client.Jar, _ = cookiejar.New(nil)
		now := r.clk.now().UnixMilli()
		token := name + "-" + device
		if err := r.st.CreateSession(ctx, store.Session{TokenHash: hashToken(token), UserID: userID, Username: name, CreatedMS: now, SeenMS: now, ExpiresMS: now + 3600_000}); err != nil {
			t.Fatal(err)
		}
		u, _ := url.Parse(r.srv.URL)
		b.client.Jar.SetCookies(u, []*http.Cookie{{Name: cookieName, Value: token}})
		return b
	}
	var ids []int64
	for _, name := range []string{"ana", "ben"} {
		id, err := r.st.CreateUser(ctx, name, "x", r.clk.now().UnixMilli())
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	laptop, phone, ben := browser(ids[0], "ana", "laptop"), browser(ids[0], "ana", "phone"), browser(ids[1], "ben", "phone")

	if code, body := laptop.do(t, "POST", "/api/sessions/sign-out-others", nil); code != 200 || !strings.Contains(body, `"signed_out":1`) {
		t.Fatalf("sign out others: %d %s", code, body)
	}
	for _, tc := range []struct {
		name string
		b    *rig
		want int
	}{{"this device", laptop, 200}, {"the user's other device", phone, 401}, {"another user", ben, 200}} {
		if code, _ := tc.b.do(t, "GET", "/api/clips", nil); code != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, code, tc.want)
		}
	}
}

func TestWrongPasswordLimit(t *testing.T) {
	r := newRig(t, Options{Mode: config.AuthPassword})
	pw, _ := r.m.Bootstrap(context.Background())
	for i := 0; i < 10; i++ {
		r.do(t, "POST", "/api/login", map[string]string{"username": "admin", "password": "guess"})
	}
	if code, _ := r.do(t, "POST", "/api/login", map[string]string{"username": "admin", "password": pw}); code != 429 {
		t.Fatalf("after 10 wrong passwords even the right one waits: %d", code)
	}
	r.clk.add(16 * time.Minute)
	if code, _ := r.do(t, "POST", "/api/login", map[string]string{"username": "admin", "password": pw}); code != 200 {
		t.Fatalf("after the wait: %d", code)
	}
}

func TestNoAuth(t *testing.T) {
	r := newRig(t, Options{Mode: config.AuthNone})
	if pw, _ := r.m.Bootstrap(context.Background()); pw != "" {
		t.Fatal("AUTH=none must not create a user")
	}
	if code, _ := r.do(t, "GET", "/api/clips", nil); code != 200 {
		t.Fatalf("AUTH=none: %d", code)
	}
	if _, body := r.do(t, "GET", "/api/auth", nil); !strings.Contains(body, `"signed_in":true`) {
		t.Fatalf("auth status: %s", body)
	}
}

func TestResetPassword(t *testing.T) {
	r := newRig(t, Options{Mode: config.AuthPassword})
	pw, _ := r.m.Bootstrap(context.Background())
	r.do(t, "POST", "/api/login", map[string]string{"username": "admin", "password": pw})
	npw, err := ResetPassword(context.Background(), r.st, AdminUser, r.clk.now())
	if err != nil || npw == pw {
		t.Fatalf("ResetPassword = %q, %v", npw, err)
	}
	if code, _ := r.do(t, "GET", "/api/clips", nil); code != 401 {
		t.Fatalf("reset must sign out existing sessions: %d", code)
	}
	if code, _ := r.do(t, "POST", "/api/login", map[string]string{"username": "admin", "password": npw}); code != 200 {
		t.Fatalf("new password: %d", code)
	}
}

func TestSafeNext(t *testing.T) {
	for in, want := range map[string]string{"/": "/", "/?cam=1&t=2": "/?cam=1&t=2", "//evil.example": "/", "https://evil.example": "/", "/\\evil": "/", "": "/"} {
		if got := safeNext(in); got != want {
			t.Errorf("safeNext(%q) = %q, want %q", in, got, want)
		}
	}
}

// ---------- OIDC against a fake provider ----------

type fakeIDP struct {
	srv       *httptest.Server
	key       *rsa.PrivateKey
	challenge string // code_challenge from the authorize redirect
	nonce     string
	badNonce  bool
	authTime  time.Time // when the provider last checked the user; zero leaves auth_time out
}

func newFakeIDP(t *testing.T, clientID string) *fakeIDP {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p := &fakeIDP{key: key}
	mux := http.NewServeMux()
	p.srv = httptest.NewServer(mux)
	t.Cleanup(p.srv.Close)
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{
			"issuer": p.srv.URL, "authorization_endpoint": p.srv.URL + "/authorize", "token_endpoint": p.srv.URL + "/token",
			"jwks_uri": p.srv.URL + "/keys", "id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "k1", Algorithm: "RS256", Use: "sig"}}})
	})
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
		if r.Form.Get("code") != "good-code" || base64.RawURLEncoding.EncodeToString(sum[:]) != p.challenge {
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"error":"invalid_grant"}`)
			return
		}
		nonce := p.nonce
		if p.badNonce {
			nonce = "something else"
		}
		now := time.Now()
		c := map[string]any{
			"iss": p.srv.URL, "aud": clientID, "sub": "user-123", "email": "richard@example.com",
			"nonce": nonce, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
		}
		if !p.authTime.IsZero() {
			c["auth_time"] = p.authTime.Unix()
		}
		claims, _ := json.Marshal(c)
		signer, _ := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: key, KeyID: "k1"}}, nil)
		jws, _ := signer.Sign(claims)
		idt, _ := jws.CompactSerialize()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"access_token": "at", "token_type": "Bearer", "expires_in": 3600, "id_token": idt})
	})
	return p
}

func TestOIDCSignIn(t *testing.T) {
	idp := newFakeIDP(t, "nvr")
	r := newRig(t, Options{Mode: config.AuthOIDC, OIDC: config.OIDC{Issuer: idp.srv.URL, ClientID: "nvr", ClientSecret: "s", Scopes: []string{"openid", "email"}, Name: "Zitadel"}})
	// The fake provider checks tokens against the real time, which keeps moving.
	r.m.now = time.Now

	if _, body := r.do(t, "GET", "/api/auth", nil); !strings.Contains(body, `"provider":"Zitadel"`) || !strings.Contains(body, `"signed_in":false`) {
		t.Fatalf("auth status: %s", body)
	}
	if code, _ := r.do(t, "POST", "/api/login", map[string]string{"username": "admin", "password": "x"}); code != 404 {
		t.Fatalf("password sign-in must be off with OIDC: %d", code)
	}

	signIn := func(next string) (callback *url.URL) {
		req, _ := http.NewRequest("GET", r.srv.URL+"/auth/oidc/login?next="+url.QueryEscape(next), nil)
		resp, err := r.client.Do(req)
		if err != nil || resp.StatusCode != 302 {
			t.Fatalf("login redirect: %v %v", resp.StatusCode, err)
		}
		loc, _ := url.Parse(resp.Header.Get("Location"))
		q := loc.Query()
		if !strings.HasPrefix(loc.String(), idp.srv.URL+"/authorize") || q.Get("code_challenge_method") != "S256" || q.Get("nonce") == "" || q.Get("state") == "" {
			t.Fatalf("authorize URL: %s", loc)
		}
		idp.challenge, idp.nonce = q.Get("code_challenge"), q.Get("nonce")
		cb, _ := url.Parse(r.srv.URL + "/auth/oidc/callback?code=good-code&state=" + url.QueryEscape(q.Get("state")))
		return cb
	}
	follow := func(u *url.URL) (int, string) {
		resp, err := r.client.Get(u.String())
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode, resp.Header.Get("Location")
	}

	// Tampered state.
	cb := signIn("/")
	bad := *cb
	bad.RawQuery = "code=good-code&state=forged"
	if _, loc := follow(&bad); !strings.HasPrefix(loc, "/?auth_error=") {
		t.Fatalf("forged state: %q", loc)
	}
	// Token with the wrong nonce.
	idp.badNonce = true
	if _, loc := follow(signIn("/")); !strings.HasPrefix(loc, "/?auth_error=") {
		t.Fatalf("wrong nonce: %q", loc)
	}
	idp.badNonce = false
	if code, _ := r.do(t, "GET", "/api/clips", nil); code != 401 {
		t.Fatalf("failed sign-ins must not create a session: %d", code)
	}

	// The real thing, returning to where the user was.
	if code, loc := follow(signIn("/?cam=1&t=5")); code != 302 || loc != "/?cam=1&t=5" {
		t.Fatalf("callback: %d %q", code, loc)
	}
	if code, body := r.do(t, "GET", "/api/clips", nil); code != 200 || body != "clips for richard@example.com" {
		t.Fatalf("after OIDC sign-in: %d %q", code, body)
	}
	if code, _ := r.do(t, "POST", "/api/password", map[string]string{"current": "a", "new": "bbbbbbbbbbbb"}); code != 404 {
		t.Fatalf("password change with OIDC: %d", code)
	}

	// The user got a users row keyed on the provider and subject, and signing
	// in again (as from another device) finds the same one.
	first := sessionUser(t, r)
	r.client.Jar, _ = cookiejar.New(nil)
	follow(signIn("/"))
	if second := sessionUser(t, r); first == 0 || second != first {
		t.Fatalf("user ids: first %d, second %d", first, second)
	}
	id, err := r.st.UpsertOIDCUser(context.Background(), idp.srv.URL, "user-123", "richard@example.com", 0)
	if err != nil || id != first {
		t.Fatalf("users row for (issuer, sub) = %d, %v; want %d", id, err, first)
	}
}

// sessionUser returns the users row id of the rig client's session.
func sessionUser(t *testing.T, r *rig) int64 {
	t.Helper()
	u, _ := url.Parse(r.srv.URL)
	for _, c := range r.client.Jar.Cookies(u) {
		if c.Name == cookieName {
			s, err := r.st.SessionByHash(context.Background(), hashToken(c.Value), 0)
			if err != nil {
				t.Fatal(err)
			}
			return s.UserID
		}
	}
	t.Fatal("no session cookie")
	return 0
}

func TestSessionWithoutUserIsSignedOut(t *testing.T) {
	r := newRig(t, Options{Mode: config.AuthOIDC, OIDC: config.OIDC{Issuer: "https://auth.example.com", ClientID: "nvr"}})
	// A session from before OIDC users had rows: no user id.
	now := r.clk.now().UnixMilli()
	if err := r.st.CreateSession(context.Background(), store.Session{TokenHash: hashToken("old"), Username: "richard@example.com", CreatedMS: now, SeenMS: now, ExpiresMS: now + 3600_000}); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(r.srv.URL)
	r.client.Jar.SetCookies(u, []*http.Cookie{{Name: cookieName, Value: "old"}})
	if code, _ := r.do(t, "GET", "/api/clips", nil); code != 401 {
		t.Fatalf("old session: %d", code)
	}
	if _, err := r.st.SessionByHash(context.Background(), hashToken("old"), now); err == nil {
		t.Fatal("the old session should be deleted")
	}
}

// oidcLogin starts a sign-in at /auth/oidc/login?<query> and returns the
// provider's authorize parameters and the callback the provider would send
// the browser back to.
func oidcLogin(t *testing.T, r *rig, idp *fakeIDP, query string) (url.Values, string) {
	t.Helper()
	resp, err := r.client.Get(r.srv.URL + "/auth/oidc/login?" + query)
	if err != nil || resp.StatusCode != 302 {
		t.Fatalf("login redirect: %v %v", resp.StatusCode, err)
	}
	resp.Body.Close()
	loc, _ := url.Parse(resp.Header.Get("Location"))
	q := loc.Query()
	idp.challenge, idp.nonce = q.Get("code_challenge"), q.Get("nonce")
	return q, r.srv.URL + "/auth/oidc/callback?code=good-code&state=" + url.QueryEscape(q.Get("state"))
}

func (r *rig) get(t *testing.T, u string) string {
	t.Helper()
	resp, err := r.client.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.Header.Get("Location")
}

func TestOIDCSignInAsProof(t *testing.T) {
	idp := newFakeIDP(t, "nvr")
	r := newRig(t, Options{Mode: config.AuthOIDC, AppLock: testLock, OIDC: config.OIDC{Issuer: idp.srv.URL, ClientID: "nvr", ClientSecret: "s", Scopes: []string{"openid"}}})
	r.m.now = time.Now

	// Silent single sign-on: the provider checked the user an hour ago.
	idp.authTime = time.Now().Add(-time.Hour)
	q, cb := oidcLogin(t, r, idp, "next=/")
	if q.Has("prompt") || q.Has("max_age") {
		t.Fatalf("a normal sign-in must stay single sign-on: %v", q)
	}
	if loc := r.get(t, cb); loc != "/" {
		t.Fatalf("callback: %q", loc)
	}
	if l := r.passkeys(t); l.VerifiedUntil != 0 {
		t.Fatalf("silent sign-in must not count as proof: %+v", l)
	}
	if code, _ := r.do(t, "POST", "/api/passkeys/begin", map[string]any{}); code != 403 {
		t.Fatalf("begin after silent sign-in: %d", code)
	}
	old := sessionToken(t, r)

	// "Confirm it's you" asks the provider to check again; one that ignores
	// that (old auth_time, or none at all) is refused and the session stays.
	for _, at := range []time.Time{time.Now().Add(-time.Hour), {}} {
		idp.authTime = at
		q, cb = oidcLogin(t, r, idp, "reauth=1&next=/%23/settings")
		if q.Get("prompt") != "login" || q.Get("max_age") != "0" {
			t.Fatalf("reauth must ask the provider to sign in again: %v", q)
		}
		if loc := r.get(t, cb); !strings.HasPrefix(loc, "/?auth_error=") {
			t.Fatalf("provider ignored prompt=login (auth_time %v): %q", at, loc)
		}
		if sessionToken(t, r) != old {
			t.Fatal("a refused re-check must leave the session alone")
		}
	}

	// The provider asked again: a new session with proof, the old one gone.
	idp.authTime = time.Now().Add(-10 * time.Second)
	_, cb = oidcLogin(t, r, idp, "reauth=1&next=/%23/settings")
	if loc := r.get(t, cb); loc != "/#/settings" {
		t.Fatalf("reauth callback: %q", loc)
	}
	if l := r.passkeys(t); l.VerifiedUntil < time.Now().Add(ProofFor-time.Minute).UnixMilli() {
		t.Fatalf("fresh sign-in should be proof: %+v", l)
	}
	if code, _ := r.do(t, "POST", "/api/passkeys/begin", map[string]any{}); code != 200 {
		t.Fatalf("begin after reauth: %d", code)
	}
	if _, err := r.st.SessionByHash(context.Background(), hashToken(old), 0); err == nil {
		t.Fatal("signing in again must end this browser's old session")
	}
}

// sessionToken returns the rig client's session cookie.
func sessionToken(t *testing.T, r *rig) string {
	t.Helper()
	u, _ := url.Parse(r.srv.URL)
	for _, c := range r.client.Jar.Cookies(u) {
		if c.Name == cookieName {
			return c.Value
		}
	}
	t.Fatal("no session cookie")
	return ""
}
