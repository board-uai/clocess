package tests

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/labstack/echo/v5"
	"github.com/pkg/sftp"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/crypto/ssh"

	"github.com/board-uai/clocess/app"
	"github.com/board-uai/clocess/config"
	"github.com/board-uai/clocess/db/sqlc"
	"github.com/board-uai/clocess/netguard"
	"github.com/board-uai/clocess/routes"
	"github.com/board-uai/clocess/sshconn"
	"github.com/board-uai/clocess/storage"
)

type testEnv struct {
	t     *testing.T
	a     *app.App
	e     *echo.Echo
	mr    *miniredis.Miniredis
	store *fakeStore
	mail  *fakeMailer
}

type sentMail struct{ to, subject, body string }

type fakeMailer struct{ sent chan sentMail }

func (f *fakeMailer) Send(_ context.Context, to, subject, body string) error {
	f.sent <- sentMail{to, subject, body}
	return nil
}

// waitMail returns the next mail or fails after a second.
func (env *testEnv) waitMail() sentMail {
	env.t.Helper()
	select {
	case m := <-env.mail.sent:
		return m
	case <-time.After(time.Second):
		env.t.Fatal("no mail was sent")
		return sentMail{}
	}
}

func newEnv(t *testing.T) *testEnv {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	logger := zerolog.Nop()
	cfg, err := config.Load(func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	masterKey := make([]byte, 32)
	if _, err := rand.Read(masterKey); err != nil {
		t.Fatal(err)
	}
	store := newFakeStore()
	mailer := &fakeMailer{sent: make(chan sentMail, 10)}
	guard := netguard.New()
	a := &app.App{
		Log:       &logger,
		Redis:     rdb,
		Store:     store,
		MasterKey: masterKey,
		Cfg:       cfg,
		Guard:     guard,
		SSH:       sshconn.Dialer{Control: guard.DialControl, Timeout: 5 * time.Second},
		Storage:   &storage.Storage{Logger: &logger, Root: t.TempDir()},
		Mailer:    mailer,
	}
	e := echo.New()
	routes.SetupRoutes(e.Group("/api"), a)
	return &testEnv{t: t, a: a, e: e, mr: mr, store: store, mail: mailer}
}

// allowLoopback lets the SSRF guard reach the in-process SSH server on 127.0.0.1.
func (env *testEnv) allowLoopback() {
	env.a.Guard.AllowIPs = []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}
}

// addUser stores a user and returns its id.
func (env *testEnv) addUser(email, password string) int32 {
	env.t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		env.t.Fatal(err)
	}
	id, err := env.store.CreateUser(context.Background(), sqlc.CreateUserParams{Email: email, PasswordHash: string(hash)})
	if err != nil {
		env.t.Fatal(err)
	}
	return id
}

// session creates a redis session for the user exactly like cache.CreateSession does.
func (env *testEnv) session(userID int32) *http.Cookie {
	env.t.Helper()
	sid := "test-session-" + strconv.Itoa(int(userID)) + "-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	if err := env.mr.Set("session:"+sid, strconv.Itoa(int(userID))); err != nil {
		env.t.Fatal(err)
	}
	if _, err := env.mr.SAdd("user_sessions:"+strconv.Itoa(int(userID)), sid); err != nil {
		env.t.Fatal(err)
	}
	return &http.Cookie{Name: "session_id", Value: sid}
}

type req struct {
	method, path string
	body         io.Reader
	contentType  string
	cookies      []*http.Cookie
}

func (env *testEnv) do(r req) *httptest.ResponseRecorder {
	env.t.Helper()
	httpReq := httptest.NewRequest(r.method, r.path, r.body)
	if r.contentType != "" {
		httpReq.Header.Set("Content-Type", r.contentType)
	}
	for _, c := range r.cookies {
		if c != nil {
			httpReq.AddCookie(c)
		}
	}
	rec := httptest.NewRecorder()
	env.e.ServeHTTP(rec, httpReq)
	return rec
}

func (env *testEnv) json(method, path string, body any, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	env.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			env.t.Fatal(err)
		}
	}
	return env.do(req{method: method, path: path, body: &buf, contentType: "application/json", cookies: cookies})
}

func expectStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status %d, want %d, body: %s", rec.Code, want, rec.Body.String())
	}
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("bad json %q: %v", rec.Body.String(), err)
	}
	return out
}

func cookieNamed(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// startSFTPServer runs an SSH server on 127.0.0.1 that accepts any key and serves SFTP on the
// local filesystem, so the real dial + sftp code path can be exercised.
func startSFTPServer(t *testing.T) (port int32, fingerprint string) {
	t.Helper()
	_, hostKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	hostSigner, err := ssh.NewSignerFromKey(hostKey)
	if err != nil {
		t.Fatal(err)
	}
	config := &ssh.ServerConfig{
		PublicKeyCallback: func(ssh.ConnMetadata, ssh.PublicKey) (*ssh.Permissions, error) { return nil, nil },
	}
	config.AddHostKey(hostSigner)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go serveSFTPConn(conn, config)
		}
	}()
	return int32(ln.Addr().(*net.TCPAddr).Port), ssh.FingerprintSHA256(hostSigner.PublicKey())
}

func serveSFTPConn(conn net.Conn, config *ssh.ServerConfig) {
	_, chans, reqs, err := ssh.NewServerConn(conn, config)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(reqs)
	for newCh := range chans {
		if newCh.ChannelType() != "session" {
			_ = newCh.Reject(ssh.UnknownChannelType, "unsupported")
			continue
		}
		ch, chReqs, err := newCh.Accept()
		if err != nil {
			continue
		}
		go func() {
			for r := range chReqs {
				ok := r.Type == "subsystem" && len(r.Payload) >= 4 && string(r.Payload[4:]) == "sftp"
				_ = r.Reply(ok, nil)
				if ok {
					go func() {
						srv, err := sftp.NewServer(ch)
						if err != nil {
							return
						}
						_ = srv.Serve()
						_ = ch.Close()
					}()
				}
			}
		}()
	}
}
