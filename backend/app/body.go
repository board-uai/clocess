package app

import (
	"io"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
)

// IdleBody wraps the request body so every read must arrive within idle of the previous one.
// The server has no whole-request read timeout (uploads have no size cap), so this is what stops
// a client from holding a connection open by trickling bytes.
func IdleBody(c *echo.Context, idle time.Duration) io.Reader {
	return &idleReader{r: c.Request().Body, rc: http.NewResponseController(c.Response()), idle: idle}
}

type idleReader struct {
	r    io.Reader
	rc   *http.ResponseController
	idle time.Duration
}

func (i *idleReader) Read(p []byte) (int, error) {
	if i.idle > 0 {
		// httptest recorders do not support deadlines; the real server does
		_ = i.rc.SetReadDeadline(time.Now().Add(i.idle))
	}
	return i.r.Read(p)
}

// IdleWriter does the same for downloads: each write must finish within idle.
func IdleWriter(c *echo.Context, idle time.Duration) io.Writer {
	return &idleWriter{w: c.Response(), rc: http.NewResponseController(c.Response()), idle: idle}
}

type idleWriter struct {
	w    io.Writer
	rc   *http.ResponseController
	idle time.Duration
}

func (i *idleWriter) Write(p []byte) (int, error) {
	if i.idle > 0 {
		_ = i.rc.SetWriteDeadline(time.Now().Add(i.idle))
	}
	return i.w.Write(p)
}
