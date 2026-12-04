package tests

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/oauth2"

	"github.com/board-uai/clocess/app"
	"github.com/board-uai/clocess/config"
	"github.com/board-uai/clocess/db/sqlc"
)

func TestInviteExpiredOrUsed(t *testing.T) {
	env := newEnv(t)
	env.store.mu.Lock()
	env.store.invites["old@example.com"] = &fakeInvite{expires: time.Now().Add(-time.Hour)}
	env.store.mu.Unlock()
	expectStatus(t, env.json(http.MethodPost, "/api/user/create", map[string]string{"email": "old@example.com", "password": "password1"}), http.StatusForbidden)
}

var tokenRe = regexp.MustCompile(`token=([A-Za-z0-9_\-%]+)`)

func TestForgotAndResetPassword(t *testing.T) {
	env := newEnv(t)
	id := env.addUser("reset@example.com", "password1")
	oldSession := env.session(id)

	// unknown email: same answer, no mail
	expectStatus(t, env.json(http.MethodPost, "/api/user/forgot_password", map[string]string{"email": "nobody@example.com"}), http.StatusOK)
	expectStatus(t, env.json(http.MethodPost, "/api/user/forgot_password", map[string]string{"email": "not an email"}), http.StatusBadRequest)

	expectStatus(t, env.json(http.MethodPost, "/api/user/forgot_password", map[string]string{"email": "reset@example.com"}), http.StatusOK)
	m := env.waitMail()
	if m.to != "reset@example.com" {
		t.Fatalf("mail went to %q", m.to)
	}
	match := tokenRe.FindStringSubmatch(m.body)
	if match == nil {
		t.Fatalf("no token link in mail: %s", m.body)
	}
	token, _ := url.QueryUnescape(match[1])

	// only the hash is stored
	env.store.mu.Lock()
	sum := sha256.Sum256([]byte(token))
	_, hashed := env.store.resets[string(sum[:])]
	_, plain := env.store.resets[token]
	env.store.mu.Unlock()
	if !hashed || plain {
		t.Fatal("reset token must be stored as its sha256 only")
	}

	expectStatus(t, env.json(http.MethodPost, "/api/user/reset_password", map[string]string{"token": token, "password": "short"}), http.StatusBadRequest)
	expectStatus(t, env.json(http.MethodPost, "/api/user/reset_password", map[string]string{"token": "wrong", "password": "password2"}), http.StatusBadRequest)
	expectStatus(t, env.json(http.MethodPost, "/api/user/reset_password", map[string]string{"token": token, "password": "password2"}), http.StatusOK)
	// single use
	expectStatus(t, env.json(http.MethodPost, "/api/user/reset_password", map[string]string{"token": token, "password": "password3"}), http.StatusBadRequest)

	expectStatus(t, env.json(http.MethodGet, "/api/user/me", nil, oldSession), http.StatusUnauthorized)
	expectStatus(t, env.json(http.MethodPost, "/api/user/login", map[string]string{"email": "reset@example.com", "password": "password2"}), http.StatusOK)
}

func TestResetTokenExpires(t *testing.T) {
	env := newEnv(t)
	env.addUser("exp@example.com", "password1")
	env.a.Cfg.PasswordResetTTL = time.Millisecond
	expectStatus(t, env.json(http.MethodPost, "/api/user/forgot_password", map[string]string{"email": "exp@example.com"}), http.StatusOK)
	match := tokenRe.FindStringSubmatch(env.waitMail().body)
	token, _ := url.QueryUnescape(match[1])
	time.Sleep(5 * time.Millisecond)
	expectStatus(t, env.json(http.MethodPost, "/api/user/reset_password", map[string]string{"token": token, "password": "password2"}), http.StatusBadRequest)
}

func TestDeleteAccount(t *testing.T) {
	env := newEnv(t)
	id := env.addUser("del@example.com", "password1")
	sess := env.session(id)
	env.store.invite("del@example.com")
	remoteID := pairRemote(t, env, sess, t.TempDir())

	expectStatus(t, env.json(http.MethodPost, "/api/user/settings/delete_account", map[string]string{"password": "wrong-pass"}, sess), http.StatusForbidden)

	// a server that still holds files blocks the delete
	env.store.mu.Lock()
	env.store.files[999] = &sqlc.File{ID: 999, UserID: id, RemoteID: remoteID, Filename: "a.txt"}
	env.store.mu.Unlock()
	expectStatus(t, env.json(http.MethodPost, "/api/user/settings/delete_account", map[string]string{"password": "password1"}, sess), http.StatusConflict)
	env.store.mu.Lock()
	delete(env.store.files, 999)
	env.store.mu.Unlock()

	expectStatus(t, env.json(http.MethodPost, "/api/user/settings/delete_account", map[string]string{"password": "password1"}, sess), http.StatusOK)
	env.store.mu.Lock()
	_, userLeft := env.store.users[id]
	_, keyLeft := env.store.secrets[remoteID]
	_, remoteLeft := env.store.remotes[remoteID]
	_, inviteLeft := env.store.invites["del@example.com"]
	env.store.mu.Unlock()
	if userLeft || keyLeft || remoteLeft || inviteLeft {
		t.Fatalf("left behind: user %v key %v remote %v invite %v", userLeft, keyLeft, remoteLeft, inviteLeft)
	}
	expectStatus(t, env.json(http.MethodGet, "/api/user/me", nil, sess), http.StatusUnauthorized)
	expectStatus(t, env.json(http.MethodPost, "/api/user/login", map[string]string{"email": "del@example.com", "password": "password1"}), http.StatusUnauthorized)
}

// fakeGoogle is an OAuth server that checks PKCE and returns a fixed email.
type fakeGoogle struct {
	mu        sync.Mutex
	challenge string
	email     string
	verified  bool
}

func startFakeGoogle(t *testing.T, env *testEnv, email string, verified bool) *fakeGoogle {
	t.Helper()
	g := &fakeGoogle{email: email, verified: verified}
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
		g.mu.Lock()
		ok := r.Form.Get("code") == "good-code" && base64.RawURLEncoding.EncodeToString(sum[:]) == g.challenge
		g.mu.Unlock()
		if !ok {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"at","token_type":"Bearer","expires_in":3600}`))
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer at" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"email": g.email, "email_verified": g.verified})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	env.a.OAuth = &oauth2.Config{
		ClientID: "cid", ClientSecret: "secret", RedirectURL: "http://localhost:8000/api/user/google/callback",
		Scopes:   []string{"openid", "email"},
		Endpoint: oauth2.Endpoint{AuthURL: srv.URL + "/auth", TokenURL: srv.URL + "/token", AuthStyle: oauth2.AuthStyleInParams},
	}
	env.a.UserInfoURL = srv.URL + "/userinfo"
	env.a.HTTPClient = srv.Client()
	return g
}

// googleLogin runs start + callback and returns the final redirect and session cookie.
func googleLogin(t *testing.T, env *testEnv, g *fakeGoogle, code string, tamperState bool) (string, *http.Cookie) {
	t.Helper()
	rec := env.do(req{method: http.MethodGet, path: "/api/user/google/start"})
	expectStatus(t, rec, http.StatusFound)
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	q := loc.Query()
	if q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" || q.Get("state") == "" {
		t.Fatalf("auth url lacks PKCE or state: %s", loc)
	}
	g.mu.Lock()
	g.challenge = q.Get("code_challenge")
	g.mu.Unlock()
	stateCookie := cookieNamed(rec, "oauth_state")
	if stateCookie == nil || !stateCookie.HttpOnly {
		t.Fatal("state cookie missing or not HttpOnly")
	}
	state := q.Get("state")
	if tamperState {
		state = "attacker-state"
	}
	rec = env.do(req{method: http.MethodGet, path: "/api/user/google/callback?state=" + url.QueryEscape(state) + "&code=" + code, cookies: []*http.Cookie{stateCookie}})
	expectStatus(t, rec, http.StatusFound)
	return rec.Header().Get("Location"), cookieNamed(rec, "session_id")
}

func TestGoogleSignIn(t *testing.T) {
	t.Run("not configured", func(t *testing.T) {
		env := newEnv(t)
		expectStatus(t, env.do(req{method: http.MethodGet, path: "/api/user/google/start"}), http.StatusNotFound)
	})
	t.Run("not invited", func(t *testing.T) {
		env := newEnv(t)
		g := startFakeGoogle(t, env, "stranger@example.com", true)
		loc, sess := googleLogin(t, env, g, "good-code", false)
		if !strings.HasSuffix(loc, "/login?error=not_invited") || sess != nil {
			t.Fatalf("redirect %q session %v", loc, sess)
		}
	})
	t.Run("invited creates account", func(t *testing.T) {
		env := newEnv(t)
		env.store.invite("new@example.com")
		g := startFakeGoogle(t, env, "New@Example.com", true)
		loc, sess := googleLogin(t, env, g, "good-code", false)
		if loc != env.a.Cfg.AppURL+"/" || sess == nil {
			t.Fatalf("redirect %q session %v", loc, sess)
		}
		rec := env.json(http.MethodGet, "/api/user/me", nil, sess)
		expectStatus(t, rec, http.StatusOK)
		if decode(t, rec)["email"] != "new@example.com" {
			t.Fatal(rec.Body.String())
		}
		// a Google-made account has no usable password
		expectStatus(t, env.json(http.MethodPost, "/api/user/login", map[string]string{"email": "new@example.com", "password": "!google"}), http.StatusUnauthorized)
	})
	t.Run("existing user", func(t *testing.T) {
		env := newEnv(t)
		env.addUser("old@example.com", "password1")
		g := startFakeGoogle(t, env, "old@example.com", true)
		loc, sess := googleLogin(t, env, g, "good-code", false)
		if loc != env.a.Cfg.AppURL+"/" || sess == nil {
			t.Fatalf("redirect %q", loc)
		}
	})
	t.Run("state mismatch", func(t *testing.T) {
		env := newEnv(t)
		env.addUser("old@example.com", "password1")
		g := startFakeGoogle(t, env, "old@example.com", true)
		loc, sess := googleLogin(t, env, g, "good-code", true)
		if !strings.HasSuffix(loc, "error=invalid_state") || sess != nil {
			t.Fatalf("redirect %q", loc)
		}
	})
	t.Run("bad code", func(t *testing.T) {
		env := newEnv(t)
		env.addUser("old@example.com", "password1")
		g := startFakeGoogle(t, env, "old@example.com", true)
		loc, sess := googleLogin(t, env, g, "bad-code", false)
		if !strings.HasSuffix(loc, "error=google_failed") || sess != nil {
			t.Fatalf("redirect %q", loc)
		}
	})
	t.Run("unverified email", func(t *testing.T) {
		env := newEnv(t)
		env.addUser("old@example.com", "password1")
		g := startFakeGoogle(t, env, "old@example.com", false)
		loc, sess := googleLogin(t, env, g, "good-code", false)
		if !strings.HasSuffix(loc, "error=email_not_verified") || sess != nil {
			t.Fatalf("redirect %q", loc)
		}
	})
}

func TestGoogleOAuthConfig(t *testing.T) {
	if app.GoogleOAuth(config.Config{}) != nil {
		t.Fatal("no client id must disable google")
	}
	c := app.GoogleOAuth(config.Config{GoogleClientID: "id", GoogleClientSecret: "s", GoogleRedirectURL: "http://localhost:8000/api/user/google/callback"})
	if c == nil || c.Endpoint.TokenURL != app.GoogleTokenURL || c.RedirectURL == "" {
		t.Fatalf("config %+v", c)
	}
	if _, err := config.Load(func(k string) string {
		if k == "GOOGLE_CLIENT_ID" {
			return "id"
		}
		return ""
	}); err == nil {
		t.Fatal("client id without secret must be a config error")
	}
}
