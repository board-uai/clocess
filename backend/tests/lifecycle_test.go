package tests

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

func upload(t *testing.T, env *testEnv, sess *http.Cookie, remoteID int32, name string, size int) *httptest.ResponseRecorder {
	t.Helper()
	body, ct := multipartBody(t, "file", name, strings.NewReader(strings.Repeat("a", size)))
	return env.do(req{method: http.MethodPost, path: fmt.Sprintf("/api/file/upload?remote_id=%d", remoteID), body: body, contentType: ct, cookies: []*http.Cookie{sess}})
}

func TestDeactivateKeepsKey(t *testing.T) {
	env := newEnv(t)
	sess := env.session(env.addUser("k@example.com", "password1"))
	id := pairRemote(t, env, sess, t.TempDir())

	expectStatus(t, env.json(http.MethodPost, "/api/remote/deactivate", map[string]any{"remote_id": id}, sess), http.StatusOK)
	env.store.mu.Lock()
	_, hasKey := env.store.secrets[id]
	env.store.mu.Unlock()
	if !hasKey {
		t.Fatal("deactivate deleted the stored key")
	}
	// a deactivated server is not listed and cannot be used
	rec := env.json(http.MethodGet, "/api/remote/get_remotes", nil, sess)
	if strings.Contains(rec.Body.String(), fmt.Sprintf(`"id":%d`, id)) {
		t.Fatalf("deactivated remote still listed: %s", rec.Body.String())
	}
	expectStatus(t, upload(t, env, sess, id, "x.txt", 10), http.StatusForbidden)
	expectStatus(t, env.json(http.MethodPost, "/api/remote/status", map[string]any{"remote_id": id}, sess), http.StatusNotFound)
}

func TestServerWithFilesCannotBeDeactivatedOrDeleted(t *testing.T) {
	env := newEnv(t)
	sess := env.session(env.addUser("w@example.com", "password1"))
	id := pairRemote(t, env, sess, t.TempDir())
	rec := upload(t, env, sess, id, "keep.txt", 100)
	expectStatus(t, rec, http.StatusOK)
	fileID := decode(t, rec)["file_id"]

	for _, path := range []string{"/api/remote/deactivate", "/api/remote/delete"} {
		rec := env.json(http.MethodPost, path, map[string]any{"remote_id": id}, sess)
		expectStatus(t, rec, http.StatusConflict)
		if !strings.Contains(rec.Body.String(), "still holds 1 file") {
			t.Fatalf("%s: unclear message %s", path, rec.Body.String())
		}
	}
	expectStatus(t, env.json(http.MethodPost, "/api/file/delete", map[string]any{"file_id": fileID}, sess), http.StatusOK)
	expectStatus(t, env.json(http.MethodPost, "/api/remote/deactivate", map[string]any{"remote_id": id}, sess), http.StatusOK)
	expectStatus(t, env.json(http.MethodPost, "/api/remote/delete", map[string]any{"remote_id": id}, sess), http.StatusOK)
}

func TestQuotaEnforced(t *testing.T) {
	env := newEnv(t)
	userID := env.addUser("quota@example.com", "password1")
	sess := env.session(userID)
	id := pairRemote(t, env, sess, t.TempDir()) // quota 1 MiB

	expectStatus(t, upload(t, env, sess, id, "a.bin", 600_000), http.StatusOK)
	expectStatus(t, upload(t, env, sess, id, "b.bin", 600_000), http.StatusRequestEntityTooLarge)

	env.store.mu.Lock()
	n := env.store.countLocked(id)
	used := env.store.usedLocked(id)
	env.store.mu.Unlock()
	if n != 1 || used != 600_000 {
		t.Fatalf("after refused upload: %d files, %d bytes", n, used)
	}

	rec := env.json(http.MethodGet, "/api/remote/get_remotes", nil, sess)
	if !strings.Contains(rec.Body.String(), `"used_bytes":600000`) {
		t.Fatalf("get_remotes does not show usage: %s", rec.Body.String())
	}

	expectStatus(t, env.json(http.MethodPost, "/api/remote/edit_remote", map[string]any{"remote_id": id, "quota_bytes": 0}, sess), http.StatusBadRequest)
	other := env.session(env.addUser("other@example.com", "password1"))
	expectStatus(t, env.json(http.MethodPost, "/api/remote/edit_remote", map[string]any{"remote_id": id, "quota_bytes": 5_000_000}, other), http.StatusNotFound)
	expectStatus(t, env.json(http.MethodPost, "/api/remote/edit_remote", map[string]any{"remote_id": id, "quota_bytes": 5_000_000}, sess), http.StatusOK)
	expectStatus(t, upload(t, env, sess, id, "b.bin", 600_000), http.StatusOK)
}

func TestUploadNeedsQuota(t *testing.T) {
	env := newEnv(t)
	sess := env.session(env.addUser("legacy@example.com", "password1"))
	id := pairRemote(t, env, sess, t.TempDir())
	env.store.mu.Lock()
	env.store.remotes[id].QuotaBytes = pgtype.Int8{} // paired before quotas existed
	env.store.mu.Unlock()
	expectStatus(t, upload(t, env, sess, id, "x.txt", 10), http.StatusConflict)
}

func TestAddRemoteNeedsQuota(t *testing.T) {
	env := newEnv(t)
	sess := env.session(env.addUser("nq@example.com", "password1"))
	key := pendingKey(t, env, sess)
	rec := env.json(http.MethodPost, "/api/remote/add_remote", map[string]any{
		"host": "10.0.0.2", "host_port": 22, "host_user": "me", "base_path": "/srv/data", "public_key": key,
	}, sess)
	expectStatus(t, rec, http.StatusBadRequest)
}
