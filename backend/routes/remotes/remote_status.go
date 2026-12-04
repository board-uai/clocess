package remotes

import (
	"errors"
	"net/http"

	"github.com/board-uai/clocess/app"
	"github.com/board-uai/clocess/db/sqlc"
	crypt "github.com/board-uai/clocess/utils"
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"
)

// RemoteStatus godoc
// @Summary      Check that a paired remote is reachable, still has the pinned host key and is writable
// @Tags         remotes
// @Accept       json
// @Param        body  body  RemoteIDDTO  true  "remote_id"
// @Success      200  "remote is online"
// @Failure      400  {object}  map[string]string
// @Failure      401  {object}  map[string]string  "invalid session"
// @Failure      404  {object}  map[string]string
// @Failure      409  {object}  map[string]string  "host key changed"
// @Failure      502  {object}  map[string]string  "remote unreachable"
// @Router       /remote/status [post]
func RemoteStatus(a *app.App) echo.HandlerFunc {
	return func(c *echo.Context) error {
		var req RemoteIDDTO
		ctx := c.Request().Context()
		userID := app.UserID(c)
		if err := c.Bind(&req); err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "bad request")
		}

		remoteInfo, err := a.Store.GetRemoteConnection(ctx, sqlc.GetRemoteConnectionParams{ID: req.RemoteID, UserID: userID})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return echo.NewHTTPError(http.StatusNotFound, "remote not found")
			}
			a.Log.Err(err).Int32("remote_id", req.RemoteID).Msg("failed to get remote connection info")
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to get remote connection info")
		}
		// an existing remote without a stored fingerprint is broken, never fall back to TOFU here
		if remoteInfo.HostKeyFingerprint.String == "" {
			a.Log.Error().Int32("remote_id", remoteInfo.ID).Msg("remote has no stored host key fingerprint")
			return echo.NewHTTPError(http.StatusInternalServerError, "remote has no stored host key")
		}
		if err := guardHost(c, a, remoteInfo.Host); err != nil {
			return err
		}
		privateKey, err := crypt.DecryptMaster(a.MasterKey, remoteInfo.EncryptedPrivateKey)
		if err != nil {
			a.Log.Err(err).Int32("remote_id", remoteInfo.ID).Msg("failed to decrypt private key")
			return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
		}
		if _, err := CheckRemote(ctx, a.SSH, &AddRemoteDTO{
			Host:     remoteInfo.Host,
			HostUser: remoteInfo.Username,
			HostPort: remoteInfo.Port,
			BasePath: remoteInfo.BasePath,
		}, a.Log, privateKey, remoteInfo.HostKeyFingerprint.String); err != nil {
			return checkErrorResponse(a, err)
		}
		return c.NoContent(http.StatusOK)
	}
}
