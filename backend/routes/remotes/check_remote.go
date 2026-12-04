package remotes

import (
	"context"
	"errors"
	"net/http"
	"path"
	"strings"

	"github.com/board-uai/clocess/app"
	"github.com/board-uai/clocess/netguard"
	"github.com/board-uai/clocess/sshconn"
	"github.com/labstack/echo/v5"
	"github.com/pkg/sftp"
	"github.com/rs/zerolog"
)

var ErrHostKeyMismatch = sshconn.ErrHostKeyMismatch

// CheckStage says how far a connection check got, so the pairing UI can say what to fix.
type CheckStage string

const (
	StageUnreachable CheckStage = "unreachable"
	StageAuth        CheckStage = "auth"
	StageHostKey     CheckStage = "host_key_changed"
	StageSFTP        CheckStage = "sftp_unavailable"
	StageNotWritable CheckStage = "not_writable"
)

type CheckError struct {
	Stage CheckStage
	Err   error
}

func (e *CheckError) Error() string { return string(e.Stage) + ": " + e.Err.Error() }
func (e *CheckError) Unwrap() error { return e.Err }

// CheckRemote does SSH auth, host-key verification, and a write/remove probe
// under BasePath to confirm it's actually writable.
//
// expectedFingerprint == "" is TOFU for a brand new remote: any key is accepted
// and its fingerprint returned for the caller to persist. Only pairing may
// pass "". For an existing remote pass the stored fingerprint; a different host
// key fails with ErrHostKeyMismatch.
func CheckRemote(ctx context.Context, dialer sshconn.Dialer, remote *AddRemoteDTO, logger *zerolog.Logger, privateKey []byte, expectedFingerprint string) (fingerprint string, err error) {
	conn, fingerprint, err := dialer.Dial(ctx, sshconn.Target{Host: remote.Host, Port: remote.HostPort, User: remote.HostUser}, privateKey, expectedFingerprint)
	if err != nil {
		switch {
		case errors.Is(err, sshconn.ErrHostKeyMismatch):
			return "", &CheckError{StageHostKey, err}
		case strings.Contains(err.Error(), "unable to authenticate"):
			return "", &CheckError{StageAuth, err}
		default:
			return "", &CheckError{StageUnreachable, err}
		}
	}
	defer func() { _ = conn.Close() }()

	sftpClient, err := sftp.NewClient(conn)
	if err != nil {
		return "", &CheckError{StageSFTP, err}
	}
	defer func() { _ = sftpClient.Close() }()

	probePath := path.Join(remote.BasePath, ".clocess_write_probe")
	probeFile, err := sftpClient.Create(probePath)
	if err != nil {
		return "", &CheckError{StageNotWritable, err}
	}
	_, werr := probeFile.Write([]byte("ok"))
	cerr := probeFile.Close()
	rerr := sftpClient.Remove(probePath)
	if err := errors.Join(werr, cerr, rerr); err != nil {
		return "", &CheckError{StageNotWritable, err}
	}
	return fingerprint, nil
}

// checkErrorResponse turns a CheckRemote error into a client message without internal detail.
func checkErrorResponse(a *app.App, err error) error {
	var ce *CheckError
	if !errors.As(err, &ce) {
		return echo.NewHTTPError(http.StatusBadGateway, "server check failed")
	}
	a.Log.Info().Str("stage", string(ce.Stage)).Err(ce.Err).Msg("server check failed")
	switch ce.Stage {
	case StageHostKey:
		return echo.NewHTTPError(http.StatusConflict, "the server's host key changed; if you reinstalled it, pair it again")
	case StageAuth:
		return echo.NewHTTPError(http.StatusBadGateway, "the server refused the key; install the public key first")
	case StageSFTP:
		return echo.NewHTTPError(http.StatusBadGateway, "the server accepted the key but SFTP is not available")
	case StageNotWritable:
		return echo.NewHTTPError(http.StatusBadGateway, "the folder does not exist or is not writable")
	default:
		return echo.NewHTTPError(http.StatusBadGateway, "cannot reach the server")
	}
}

// guardHost rejects hosts that point into the backend's own network (SSRF).
func guardHost(c *echo.Context, a *app.App, host string) error {
	if err := a.Guard.CheckHost(c.Request().Context(), host); err != nil {
		if errors.Is(err, netguard.ErrBlocked) {
			return echo.NewHTTPError(http.StatusBadRequest, "this host is not allowed: use the server's LAN, Tailscale or public address")
		}
		return echo.NewHTTPError(http.StatusBadRequest, "cannot resolve host")
	}
	return nil
}
