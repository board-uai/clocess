package tests

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
)

// multipartBody streams content through a pipe so the handler sees a body it cannot size up front.
func multipartBody(t *testing.T, field, filename string, content io.Reader) (io.Reader, string) {
	t.Helper()
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		_ = mw.WriteField("note", "ignored field before the file")
		w, err := mw.CreateFormFile(field, filename)
		if err != nil {
			_ = pw.CloseWithError(err)
			return
		}
		if _, err := io.Copy(w, content); err != nil {
			_ = pw.CloseWithError(err)
			return
		}
		_ = pw.CloseWithError(mw.Close())
	}()
	return pr, mw.FormDataContentType()
}

func TestUploadDownloadDeleteLocal(t *testing.T) {
	env := newEnv(t)
	sess := env.session(env.addUser("f@example.com", "password1"))
	remoteID := pairRemote(t, env, sess, t.TempDir())

	content := strings.Repeat("0123456789", 100_000) // 1 MB, larger than one read buffer
	body, ct := multipartBody(t, "file", "notes.txt", strings.NewReader(content))
	rec := env.do(req{method: http.MethodPost, path: fmt.Sprintf("/api/file/upload?remote_id=%d", remoteID), body: body, contentType: ct, cookies: []*http.Cookie{sess}})
	expectStatus(t, rec, http.StatusOK)
	fileID := int(decode(t, rec)["file_id"].(float64))

	rec = env.json(http.MethodGet, "/api/file/get_all", nil, sess)
	expectStatus(t, rec, http.StatusOK)
	if !strings.Contains(rec.Body.String(), "notes.txt") {
		t.Fatalf("get_all: %s", rec.Body.String())
	}

	rec = env.do(req{method: http.MethodGet, path: fmt.Sprintf("/api/file/download?file_id=%d", fileID), cookies: []*http.Cookie{sess}})
	expectStatus(t, rec, http.StatusOK)
	if !bytes.Equal(rec.Body.Bytes(), []byte(content)) {
		t.Fatalf("downloaded %d bytes, want %d", rec.Body.Len(), len(content))
	}

	expectStatus(t, env.json(http.MethodPost, "/api/file/delete", map[string]any{"file_id": fileID}, sess), http.StatusOK)
	expectStatus(t, env.json(http.MethodPost, "/api/file/delete", map[string]any{"file_id": fileID}, sess), http.StatusNotFound)
}

func TestUploadRejects(t *testing.T) {
	env := newEnv(t)
	sess := env.session(env.addUser("g@example.com", "password1"))
	remoteID := pairRemote(t, env, sess, t.TempDir())
	other := env.session(env.addUser("h@example.com", "password1"))

	body, ct := multipartBody(t, "file", "x.txt", strings.NewReader("x"))
	rec := env.do(req{method: http.MethodPost, path: fmt.Sprintf("/api/file/upload?remote_id=%d", remoteID), body: body, contentType: ct, cookies: []*http.Cookie{other}})
	expectStatus(t, rec, http.StatusForbidden)

	rec = env.do(req{method: http.MethodPost, path: fmt.Sprintf("/api/file/upload?remote_id=%d", remoteID), body: strings.NewReader("raw"), contentType: "text/plain", cookies: []*http.Cookie{sess}})
	expectStatus(t, rec, http.StatusBadRequest)

	body, ct = multipartBody(t, "other", "x.txt", strings.NewReader("x"))
	rec = env.do(req{method: http.MethodPost, path: fmt.Sprintf("/api/file/upload?remote_id=%d", remoteID), body: body, contentType: ct, cookies: []*http.Cookie{sess}})
	expectStatus(t, rec, http.StatusBadRequest)
}
