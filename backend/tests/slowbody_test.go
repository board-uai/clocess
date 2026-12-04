package tests

import (
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// A client that stops sending the upload body must be cut after the body idle timeout,
// even though the server has no whole-request read timeout.
func TestUploadStalledBodyIsCut(t *testing.T) {
	env := newEnv(t)
	sess := env.session(env.addUser("slow@example.com", "password1"))
	remoteID := pairRemote(t, env, sess, t.TempDir())
	env.a.Cfg.BodyIdleTimeout = 200 * time.Millisecond

	srv := httptest.NewServer(env.e)
	defer srv.Close()

	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		w, _ := mw.CreateFormFile("file", "slow.bin")
		_, _ = w.Write([]byte("first bytes"))
		// then stall far longer than the idle timeout
		time.Sleep(3 * time.Second)
		_ = pw.Close()
	}()
	httpReq, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/api/file/upload?remote_id=%d", srv.URL, remoteID), pr)
	httpReq.Header.Set("Content-Type", mw.FormDataContentType())
	httpReq.AddCookie(sess)

	start := time.Now()
	resp, err := http.DefaultClient.Do(httpReq)
	elapsed := time.Since(start)
	if err == nil {
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			t.Fatal("stalled upload succeeded")
		}
	}
	if elapsed > 2*time.Second {
		t.Fatalf("stalled upload held the connection for %v", elapsed)
	}
}
