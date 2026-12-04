package tests

import (
	"net/http"
	"testing"
)

// every route that acts on an account must answer 401 without a session
var authedRoutes = []struct{ method, path string }{
	{http.MethodGet, "/api/user/me"},
	{http.MethodPost, "/api/user/settings/deactivate"},
	{http.MethodPatch, "/api/user/settings/change_password"},
	{http.MethodPost, "/api/user/settings/delete_account"},
	{http.MethodGet, "/api/file/get_all"},
	{http.MethodPost, "/api/file/delete"},
	{http.MethodPost, "/api/file/upload"},
	{http.MethodGet, "/api/file/download"},
	{http.MethodGet, "/api/remote/get_key"},
	{http.MethodGet, "/api/remote/get_remotes"},
	{http.MethodPost, "/api/remote/add_remote"},
	{http.MethodPost, "/api/remote/check_connection"},
	{http.MethodPost, "/api/remote/edit_remote"},
	{http.MethodPost, "/api/remote/status"},
	{http.MethodPost, "/api/remote/deactivate"},
	{http.MethodPost, "/api/remote/delete"},
}

func TestAuthedRoutesRequireSession(t *testing.T) {
	env := newEnv(t)
	bogus := &http.Cookie{Name: "session_id", Value: "not-a-session"}
	for _, r := range authedRoutes {
		for _, c := range []*http.Cookie{nil, bogus} {
			rec := env.json(r.method, r.path, map[string]any{}, c)
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("%s %s with cookie %v: status %d, want 401", r.method, r.path, c != nil, rec.Code)
			}
		}
	}
}

func TestRegisterAndLogin(t *testing.T) {
	env := newEnv(t)
	body := map[string]string{"email": "a@example.com", "password": "password1"}

	// invite-only: no invite, no account
	expectStatus(t, env.json(http.MethodPost, "/api/user/create", body), http.StatusForbidden)
	env.store.invite("a@example.com")

	rec := env.json(http.MethodPost, "/api/user/create", body)
	expectStatus(t, rec, http.StatusCreated)
	if cookieNamed(rec, "session_id") == nil {
		t.Fatal("register did not set a session cookie")
	}
	expectStatus(t, env.json(http.MethodPost, "/api/user/create", body), http.StatusConflict)
	expectStatus(t, env.json(http.MethodPost, "/api/user/create", map[string]string{"email": "A@x", "password": "password1"}), http.StatusBadRequest)

	rec = env.json(http.MethodPost, "/api/user/login", body)
	expectStatus(t, rec, http.StatusOK)
	sess := cookieNamed(rec, "session_id")

	rec = env.json(http.MethodGet, "/api/user/me", nil, sess)
	expectStatus(t, rec, http.StatusOK)
	if decode(t, rec)["email"] != "a@example.com" {
		t.Fatalf("me returned %s", rec.Body.String())
	}

	expectStatus(t, env.json(http.MethodPost, "/api/user/login", map[string]string{"email": "a@example.com", "password": "wrong-pass"}), http.StatusUnauthorized)
	expectStatus(t, env.json(http.MethodPost, "/api/user/login", map[string]string{"email": "nobody@example.com", "password": "password1"}), http.StatusUnauthorized)

	expectStatus(t, env.json(http.MethodPost, "/api/user/logout", nil, sess), http.StatusOK)
	expectStatus(t, env.json(http.MethodGet, "/api/user/me", nil, sess), http.StatusUnauthorized)
}

func TestChangePassword(t *testing.T) {
	env := newEnv(t)
	id := env.addUser("b@example.com", "password1")
	sess := env.session(id)

	expectStatus(t, env.json(http.MethodPatch, "/api/user/settings/change_password",
		map[string]string{"old_password": "wrong-old", "password": "password2"}, sess), http.StatusForbidden)
	expectStatus(t, env.json(http.MethodPatch, "/api/user/settings/change_password",
		map[string]string{"old_password": "password1", "password": "short"}, sess), http.StatusBadRequest)

	rec := env.json(http.MethodPatch, "/api/user/settings/change_password",
		map[string]string{"old_password": "password1", "password": "password2"}, sess)
	expectStatus(t, rec, http.StatusOK)
	// the old session is gone, the response carries a new one
	expectStatus(t, env.json(http.MethodGet, "/api/user/me", nil, sess), http.StatusUnauthorized)
	expectStatus(t, env.json(http.MethodGet, "/api/user/me", nil, cookieNamed(rec, "session_id")), http.StatusOK)
	expectStatus(t, env.json(http.MethodPost, "/api/user/login", map[string]string{"email": "b@example.com", "password": "password2"}), http.StatusOK)
}

func TestDeactivateUser(t *testing.T) {
	env := newEnv(t)
	id := env.addUser("c@example.com", "password1")
	sess := env.session(id)
	expectStatus(t, env.json(http.MethodPost, "/api/user/settings/deactivate", nil, sess), http.StatusOK)
	expectStatus(t, env.json(http.MethodGet, "/api/user/me", nil, sess), http.StatusUnauthorized)
	expectStatus(t, env.json(http.MethodPost, "/api/user/login", map[string]string{"email": "c@example.com", "password": "password1"}), http.StatusForbidden)
}
