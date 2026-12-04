package remotes

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/labstack/echo/v5"

	"github.com/board-uai/clocess/app"
	"github.com/board-uai/clocess/db/sqlc"
)

// DeactivateRemote godoc
// @Summary      Deactivate a remote and drop its stored private key
// @Tags         remotes
// @Accept       json
// @Param        body  body  RemoteIDDTO  true  "remote_id"
// @Success      200  "remote deactivated"
// @Failure      400  {object}  map[string]string
// @Failure      401  {object}  map[string]string  "invalid session"
// @Failure      404  {object}  map[string]string
// @Failure      500  {object}  map[string]string
// @Router       /remote/deactivate [post]
func DeactivateRemote(a *app.App) echo.HandlerFunc {
	return func(c *echo.Context) error {
		var req RemoteIDDTO
		ctx := c.Request().Context()
		userID := app.UserID(c)
		if err := c.Bind(&req); err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "bad request")
		}
		rows, err := a.Store.DeactivateUserRemote(ctx, sqlc.DeactivateUserRemoteParams{ID: req.RemoteID, UserID: userID})
		if err != nil {
			a.Log.Err(err).Int32("userID", userID).Int32("remote_id", req.RemoteID).Msg("failed to deactivate remote")
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to deactivate remote")
		}
		if rows == 0 {
			return echo.NewHTTPError(http.StatusNotFound, "remote not found")
		}
		a.Log.Info().Int32("userID", userID).Int32("remote_id", req.RemoteID).Msg("remote was deactivated")
		return c.NoContent(http.StatusOK)
	}
}

// DeleteRemote godoc
// @Summary      Delete a remote and its stored private key
// @Tags         remotes
// @Accept       json
// @Param        body  body  RemoteIDDTO  true  "remote_id"
// @Success      200  "remote deleted"
// @Failure      400  {object}  map[string]string
// @Failure      401  {object}  map[string]string  "invalid session"
// @Failure      404  {object}  map[string]string
// @Failure      409  {object}  map[string]string  "remote still has files"
// @Failure      500  {object}  map[string]string
// @Router       /remote/delete [post]
func DeleteRemote(a *app.App) echo.HandlerFunc {
	return func(c *echo.Context) error {
		var req RemoteIDDTO
		ctx := c.Request().Context()
		userID := app.UserID(c)
		if err := c.Bind(&req); err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "bad request")
		}
		rows, err := a.Store.DeleteUserRemote(ctx, sqlc.DeleteUserRemoteParams{ID: req.RemoteID, UserID: userID})
		if err != nil {
			// files.remote_id has no cascade, so a remote with files can't be deleted
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23503" {
				return echo.NewHTTPError(http.StatusConflict, "remote still has files")
			}
			a.Log.Err(err).Int32("userID", userID).Int32("remote_id", req.RemoteID).Msg("failed to delete remote")
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to delete remote")
		}
		if rows == 0 {
			return echo.NewHTTPError(http.StatusNotFound, "remote not found")
		}
		a.Log.Info().Int32("userID", userID).Int32("remote_id", req.RemoteID).Msg("remote was deleted")
		return c.NoContent(http.StatusOK)
	}
}
