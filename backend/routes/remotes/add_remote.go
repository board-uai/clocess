package remotes

import (
	"net/http"
	"path"
	"strings"

	"github.com/board-uai/clocess/app"
	"github.com/board-uai/clocess/cache"
	"github.com/board-uai/clocess/db/sqlc"
	crypt "github.com/board-uai/clocess/utils"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v5"
)

func (r *AddRemoteDTO) validate() error {
	r.Host = strings.TrimSpace(r.Host)
	r.HostUser = strings.TrimSpace(r.HostUser)
	if r.Host == "" || len(r.Host) > 253 || strings.ContainsAny(r.Host, " /@") {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid host")
	}
	if r.HostPort < 1 || r.HostPort > 65535 {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid port")
	}
	if r.HostUser == "" || len(r.HostUser) > 64 || strings.ContainsAny(r.HostUser, " /@:") {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid user")
	}
	if !path.IsAbs(r.BasePath) || strings.ContainsRune(r.BasePath, 0) || path.Clean(r.BasePath) == "/" {
		return echo.NewHTTPError(http.StatusBadRequest, "base path must be an absolute folder other than /")
	}
	r.BasePath = path.Clean(r.BasePath)
	return nil
}

// pendingKey returns the key pair GET /remote/get_key parked in the session, after checking the
// client still holds the same public key.
func pendingKey(c *echo.Context, a *app.App, clientPublicKey string) (publicKey string, encryptedPrivate []byte, privatePEM []byte, err error) {
	sessionData, err := cache.GetSessionData(c, a.Redis, a.Log)
	if err != nil {
		return "", nil, nil, echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}
	publicKey = strings.TrimSpace(sessionData["publicKey"])
	if publicKey == "" {
		return "", nil, nil, echo.NewHTTPError(http.StatusBadRequest, "no pending key, request a new one with get_key")
	}
	if strings.TrimSpace(clientPublicKey) != publicKey {
		return "", nil, nil, echo.NewHTTPError(http.StatusBadRequest, "public key does not match the pending key")
	}
	encryptedPrivate = []byte(sessionData["privateKey"])
	privatePEM, err = crypt.DecryptMaster(a.MasterKey, encryptedPrivate)
	if err != nil {
		a.Log.Err(err).Msg("failed to decrypt pending private key")
		return "", nil, nil, echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}
	return publicKey, encryptedPrivate, privatePEM, nil
}

// AddUserRemote godoc
// @Summary      Pair a remote server (SSH/SFTP) for the current user
// @Description  Client must already hold the public key returned by GET /remote/get_key and have installed it on the server.
// @Tags         remotes
// @Accept       json
// @Param        body  body  AddRemoteDTO  true  "host, host_user, host_port, base_path, public_key, quota_bytes"
// @Success      201  {object}  map[string]any  "remote_id"
// @Failure      400  {object}  map[string]string
// @Failure      401  {object}  map[string]string
// @Failure      502  {object}  map[string]string  "server check failed"
// @Router       /remote/add_remote [post]
func AddUserRemote(a *app.App) echo.HandlerFunc {
	return func(c *echo.Context) error {
		var req AddRemoteDTO
		ctx := c.Request().Context()
		userID := app.UserID(c)
		if err := c.Bind(&req); err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "bad request")
		}
		if err := req.validate(); err != nil {
			return err
		}
		if req.QuotaBytes <= 0 {
			return echo.NewHTTPError(http.StatusBadRequest, "quota_bytes must be a positive number of bytes")
		}
		if err := guardHost(c, a, req.Host); err != nil {
			return err
		}
		publicKey, encryptedPrivate, privatePEM, err := pendingKey(c, a, req.PublicKey)
		if err != nil {
			return err
		}

		fingerprint, err := CheckRemote(ctx, a.SSH, &req, a.Log, privatePEM, "")
		if err != nil {
			return checkErrorResponse(a, err)
		}

		remoteID, err := a.Store.CreateRemote(ctx, sqlc.CreateRemoteParams{
			UserID:             userID,
			Host:               req.Host,
			Port:               req.HostPort,
			Username:           req.HostUser,
			BasePath:           req.BasePath,
			PublicKey:          publicKey,
			HostKeyFingerprint: pgtype.Text{String: fingerprint, Valid: true},
			QuotaBytes:         pgtype.Int8{Int64: req.QuotaBytes, Valid: true},
		})
		if err != nil {
			a.Log.Err(err).Msg("failed to create a record for remote in db")
			return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
		}
		if _, err = a.Store.CreateRemoteSecret(ctx, sqlc.CreateRemoteSecretParams{
			RemoteID:            pgtype.Int4{Int32: remoteID, Valid: true},
			EncryptedPrivateKey: encryptedPrivate,
			KeyVersion:          1,
		}); err != nil {
			a.Log.Err(err).Msg("failed to create a record for remote secret in db")
			return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
		}
		return c.JSON(http.StatusCreated, map[string]any{"remote_id": remoteID})
	}
}

// CheckConnection godoc
// @Summary      Live connection check for the pairing step
// @Description  Same checks as add_remote (reachability, key accepted, SFTP, folder writable) without saving anything.
// @Tags         remotes
// @Accept       json
// @Param        body  body  AddRemoteDTO  true  "host, host_user, host_port, base_path, public_key"
// @Success      200  {object}  map[string]any  "ok, host_key_fingerprint"
// @Failure      400  {object}  map[string]string
// @Failure      401  {object}  map[string]string
// @Failure      502  {object}  map[string]string  "which step failed"
// @Router       /remote/check_connection [post]
func CheckConnection(a *app.App) echo.HandlerFunc {
	return func(c *echo.Context) error {
		var req AddRemoteDTO
		if err := c.Bind(&req); err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "bad request")
		}
		if err := req.validate(); err != nil {
			return err
		}
		if err := guardHost(c, a, req.Host); err != nil {
			return err
		}
		_, _, privatePEM, err := pendingKey(c, a, req.PublicKey)
		if err != nil {
			return err
		}
		fingerprint, err := CheckRemote(c.Request().Context(), a.SSH, &req, a.Log, privatePEM, "")
		if err != nil {
			return checkErrorResponse(a, err)
		}
		return c.JSON(http.StatusOK, map[string]any{"ok": true, "host_key_fingerprint": fingerprint})
	}
}
