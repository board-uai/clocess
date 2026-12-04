package remotes

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/labstack/echo/v5"

	"github.com/board-uai/clocess/app"
	"github.com/board-uai/clocess/db/sqlc"
)

func holdsFilesError(action string, n int64) error {
	return echo.NewHTTPError(http.StatusConflict,
		fmt.Sprintf("this server still holds %d file(s) stored through clocess; delete them before you %s it", n, action))
}

// checkRemoteEmpty returns 404 for a foreign or unknown remote and 409 while it holds files.
func checkRemoteEmpty(c *echo.Context, a *app.App, remoteID int32, action string) error {
	usage, err := a.Store.GetRemoteUsage(c.Request().Context(), sqlc.GetRemoteUsageParams{ID: remoteID, UserID: app.UserID(c)})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return echo.NewHTTPError(http.StatusNotFound, "remote not found")
		}
		a.Log.Err(err).Int32("remote_id", remoteID).Msg("failed to read remote usage")
		return echo.NewHTTPError(http.StatusInternalServerError, "internal error")
	}
	if usage.FileCount > 0 {
		return holdsFilesError(action, usage.FileCount)
	}
	return nil
}

// DeactivateRemote godoc
// @Summary      Deactivate a remote; its stored key is kept
// @Description  Refused with 409 while the server holds files stored through clocess.
// @Tags         remotes
// @Accept       json
// @Param        body  body  RemoteIDDTO  true  "remote_id"
// @Success      200  "remote deactivated"
// @Failure      400  {object}  map[string]string
// @Failure      401  {object}  map[string]string  "invalid session"
// @Failure      404  {object}  map[string]string
// @Failure      409  {object}  map[string]string  "server still holds files"
// @Failure      500  {object}  map[string]string
// @Router       /remote/deactivate [post]
func DeactivateRemote(a *app.App) echo.HandlerFunc {
	return func(c *echo.Context) error {
		var req RemoteIDDTO
		userID := app.UserID(c)
		if err := c.Bind(&req); err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "bad request")
		}
		if err := checkRemoteEmpty(c, a, req.RemoteID, "deactivate"); err != nil {
			return err
		}
		rows, err := a.Store.DeactivateUserRemote(c.Request().Context(), sqlc.DeactivateUserRemoteParams{ID: req.RemoteID, UserID: userID})
		if err != nil {
			a.Log.Err(err).Int32("userID", userID).Int32("remote_id", req.RemoteID).Msg("failed to deactivate remote")
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to deactivate remote")
		}
		if rows == 0 {
			// a file arrived between the check and the update
			return holdsFilesError("deactivate", 1)
		}
		a.Log.Info().Int32("userID", userID).Int32("remote_id", req.RemoteID).Msg("remote was deactivated")
		return c.NoContent(http.StatusOK)
	}
}

// DeleteRemote godoc
// @Summary      Delete a remote and its stored private key
// @Description  Refused with 409 while the server holds files stored through clocess.
// @Tags         remotes
// @Accept       json
// @Param        body  body  RemoteIDDTO  true  "remote_id"
// @Success      200  "remote deleted"
// @Failure      400  {object}  map[string]string
// @Failure      401  {object}  map[string]string  "invalid session"
// @Failure      404  {object}  map[string]string
// @Failure      409  {object}  map[string]string  "server still holds files"
// @Failure      500  {object}  map[string]string
// @Router       /remote/delete [post]
func DeleteRemote(a *app.App) echo.HandlerFunc {
	return func(c *echo.Context) error {
		var req RemoteIDDTO
		userID := app.UserID(c)
		if err := c.Bind(&req); err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "bad request")
		}
		if err := checkRemoteEmpty(c, a, req.RemoteID, "delete"); err != nil {
			return err
		}
		rows, err := a.Store.DeleteUserRemote(c.Request().Context(), sqlc.DeleteUserRemoteParams{ID: req.RemoteID, UserID: userID})
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23503" {
				return holdsFilesError("delete", 1)
			}
			a.Log.Err(err).Int32("userID", userID).Int32("remote_id", req.RemoteID).Msg("failed to delete remote")
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to delete remote")
		}
		if rows == 0 {
			return holdsFilesError("delete", 1)
		}
		a.Log.Info().Int32("userID", userID).Int32("remote_id", req.RemoteID).Msg("remote was deleted")
		return c.NoContent(http.StatusOK)
	}
}
