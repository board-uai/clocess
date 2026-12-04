package tests

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// pendingKey calls get_key and returns the public key parked in the session.
func pendingKey(t *testing.T, env *testEnv, sess *http.Cookie) string {
	t.Helper()
	rec := env.json(http.MethodGet, "/api/remote/get_key", nil, sess)
	expectStatus(t, rec, http.StatusOK)
	key, _ := decode(t, rec)["publicClientKey"].(string)
	if key == "" {
		t.Fatal("no public key returned")
	}
	return key
}

// pairRemote pairs the in-process SFTP server with base path root and returns its id.
func pairRemote(t *testing.T, env *testEnv, sess *http.Cookie, root string) int32 {
	t.Helper()
	env.allowLoopback()
	port, _ := startSFTPServer(t)
	key := pendingKey(t, env, sess)
	rec := env.json(http.MethodPost, "/api/remote/add_remote", map[string]any{
		"host": "127.0.0.1", "host_port": port, "host_user": "me", "base_path": root, "public_key": key,
		"quota_bytes": 1 << 20,
	}, sess)
	expectStatus(t, rec, http.StatusCreated)
	return int32(decode(t, rec)["remote_id"].(float64))
}

func TestAddRemoteBlocksInternalHosts(t *testing.T) {
	env := newEnv(t)
	sess := env.session(env.addUser("r@example.com", "password1"))
	key := pendingKey(t, env, sess)
	for _, host := range []string{"127.0.0.1", "169.254.169.254", "postgres", "clocess_redis", "localhost", "[::1]"} {
		for _, path := range []string{"/api/remote/add_remote", "/api/remote/check_connection"} {
			rec := env.json(http.MethodPost, path, map[string]any{
				"host": host, "host_port": 22, "host_user": "me", "base_path": "/srv/data", "public_key": key, "quota_bytes": 1000,
			}, sess)
			if rec.Code != http.StatusBadRequest {
				t.Errorf("%s host %q: status %d, want 400 (%s)", path, host, rec.Code, rec.Body.String())
			}
		}
	}
}

func TestAddRemoteValidation(t *testing.T) {
	env := newEnv(t)
	sess := env.session(env.addUser("v@example.com", "password1"))
	key := pendingKey(t, env, sess)
	for name, body := range map[string]map[string]any{
		"relative base":  {"host": "10.0.0.2", "host_port": 22, "host_user": "me", "base_path": "data", "public_key": key, "quota_bytes": 1000},
		"root base":      {"host": "10.0.0.2", "host_port": 22, "host_user": "me", "base_path": "/", "public_key": key, "quota_bytes": 1000},
		"bad port":       {"host": "10.0.0.2", "host_port": 70000, "host_user": "me", "base_path": "/srv", "public_key": key, "quota_bytes": 1000},
		"wrong key":      {"host": "10.0.0.2", "host_port": 22, "host_user": "me", "base_path": "/srv", "public_key": "ssh-rsa AAAA other", "quota_bytes": 1000},
		"empty user":     {"host": "10.0.0.2", "host_port": 22, "host_user": "", "base_path": "/srv", "public_key": key, "quota_bytes": 1000},
		"user with host": {"host": "10.0.0.2", "host_port": 22, "host_user": "me@evil", "base_path": "/srv", "public_key": key, "quota_bytes": 1000},
	} {
		if rec := env.json(http.MethodPost, "/api/remote/add_remote", body, sess); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400 (%s)", name, rec.Code, rec.Body.String())
		}
	}
}

func TestPairCheckAndStatus(t *testing.T) {
	env := newEnv(t)
	sess := env.session(env.addUser("p@example.com", "password1"))
	root := t.TempDir()

	env.allowLoopback()
	port, fingerprint := startSFTPServer(t)
	key := pendingKey(t, env, sess)
	body := map[string]any{"host": "127.0.0.1", "host_port": port, "host_user": "me", "base_path": root, "public_key": key, "quota_bytes": 1 << 20}

	rec := env.json(http.MethodPost, "/api/remote/check_connection", body, sess)
	expectStatus(t, rec, http.StatusOK)
	if decode(t, rec)["host_key_fingerprint"] != fingerprint {
		t.Fatalf("fingerprint mismatch: %s", rec.Body.String())
	}

	bad := map[string]any{"host": "127.0.0.1", "host_port": port, "host_user": "me", "base_path": filepath.Join(root, "missing"), "public_key": key, "quota_bytes": 1 << 20}
	expectStatus(t, env.json(http.MethodPost, "/api/remote/check_connection", bad, sess), http.StatusBadGateway)

	rec = env.json(http.MethodPost, "/api/remote/add_remote", body, sess)
	expectStatus(t, rec, http.StatusCreated)
	remoteID := decode(t, rec)["remote_id"]

	if _, err := os.Stat(filepath.Join(root, ".clocess_write_probe")); !os.IsNotExist(err) {
		t.Fatalf("write probe left behind: %v", err)
	}

	rec = env.json(http.MethodGet, "/api/remote/get_remotes", nil, sess)
	expectStatus(t, rec, http.StatusOK)
	if list, _ := decode(t, rec)["remotes"].([]any); len(list) != 1 {
		t.Fatalf("get_remotes: %s", rec.Body.String())
	}

	expectStatus(t, env.json(http.MethodPost, "/api/remote/status", map[string]any{"remote_id": remoteID}, sess), http.StatusOK)
	expectStatus(t, env.json(http.MethodPost, "/api/remote/status", map[string]any{"remote_id": 9999}, sess), http.StatusNotFound)

	// another user cannot see or probe it
	other := env.session(env.addUser("q@example.com", "password1"))
	expectStatus(t, env.json(http.MethodPost, "/api/remote/status", map[string]any{"remote_id": remoteID}, other), http.StatusNotFound)
}

func TestStatusDetectsChangedHostKey(t *testing.T) {
	env := newEnv(t)
	sess := env.session(env.addUser("hk@example.com", "password1"))
	id := pairRemote(t, env, sess, t.TempDir())
	env.store.mu.Lock()
	env.store.remotes[id].HostKeyFingerprint.String = "SHA256:someone-else"
	env.store.mu.Unlock()
	expectStatus(t, env.json(http.MethodPost, "/api/remote/status", map[string]any{"remote_id": id}, sess), http.StatusConflict)
}

func TestDeactivateAndDeleteRemote(t *testing.T) {
	env := newEnv(t)
	sess := env.session(env.addUser("d@example.com", "password1"))
	id := pairRemote(t, env, sess, t.TempDir())
	other := env.session(env.addUser("e@example.com", "password1"))

	expectStatus(t, env.json(http.MethodPost, "/api/remote/deactivate", map[string]any{"remote_id": id}, other), http.StatusNotFound)
	expectStatus(t, env.json(http.MethodPost, "/api/remote/delete", map[string]any{"remote_id": id}, other), http.StatusNotFound)
	expectStatus(t, env.json(http.MethodPost, "/api/remote/deactivate", map[string]any{"remote_id": id}, sess), http.StatusOK)
	expectStatus(t, env.json(http.MethodPost, "/api/remote/delete", map[string]any{"remote_id": id}, sess), http.StatusOK)
	expectStatus(t, env.json(http.MethodPost, "/api/remote/delete", map[string]any{"remote_id": id}, sess), http.StatusNotFound)
}
