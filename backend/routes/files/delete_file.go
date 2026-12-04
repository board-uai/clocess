package files

import (
	"errors"
	"net/http"

	"github.com/board-uai/clocess/app"
	"github.com/board-uai/clocess/db/sqlc"
	"github.com/board-uai/clocess/storage"
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"
)

// DeleteFile godoc
// @Summary      Delete a file
// @Tags         files
// @Accept       json
// @Param        body  body  deleteFileDTO  true  "file_id"
// @Success      200
// @Failure      400  {object}  map[string]string
// @Failure      401  {object}  map[string]string
// @Failure      404  {object}  map[string]string
// @Failure      500  {object}  map[string]string
// @Router       /file/delete [post]
func DeleteFile(a *app.App) echo.HandlerFunc {
	return func(c *echo.Context) error {
		var req deleteFileDTO
		ctx := c.Request().Context()
		userID := app.UserID(c)
		if err := c.Bind(&req); err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "bad request")
		}
		userFile, err := a.Store.GetUserFile(ctx, sqlc.GetUserFileParams{ID: req.FileID, UserID: userID})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return echo.NewHTTPError(http.StatusNotFound, "file not found")
			}
			a.Log.Err(err).Int32("file_id", req.FileID).Msg("failed to get file")
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to get file")
		}
		if err := a.Storage.DeleteFile(storage.RemoteConnection{UserID: userID, RemoteID: userFile.RemoteID}, int(req.FileID), userFile.Filename); err != nil {
			a.Log.Err(err).Int32("file_id", req.FileID).Msg("failed to delete file from disk")
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to delete file")
		}
		if _, err := a.Store.DeleteFile(ctx, sqlc.DeleteFileParams{ID: req.FileID, UserID: userID}); err != nil {
			a.Log.Err(err).Int32("file_id", req.FileID).Msg("failed to delete file record")
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to delete file")
		}
		return c.NoContent(http.StatusOK)
	}
}
