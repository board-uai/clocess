package files

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/board-uai/clocess/app"
	"github.com/board-uai/clocess/db/sqlc"
	"github.com/board-uai/clocess/storage"
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"
)

var quoteEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\r", "", "\n", "")

// DownloadUserFile godoc
// @Summary      Download a file
// @Tags         files
// @Produce      application/octet-stream
// @Param        file_id  query  int  true  "file id"
// @Success      200  {file}  file
// @Failure      400  {object}  map[string]string
// @Failure      401  {object}  map[string]string
// @Failure      404  {object}  map[string]string
// @Failure      500  {object}  map[string]string
// @Router       /file/download [get]
func DownloadUserFile(a *app.App) echo.HandlerFunc {
	return func(c *echo.Context) error {
		var req downloadFileDTO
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
		file, err := a.Storage.Read(storage.RemoteConnection{UserID: userID, RemoteID: userFile.RemoteID}, int(req.FileID), userFile.Filename)
		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to get file")
		}
		defer func() { _ = file.Close() }()
		return streamDownload(c, a, userFile.Filename, file)
	}
}

func streamDownload(c *echo.Context, a *app.App, filename string, src io.Reader) error {
	contentType := mime.TypeByExtension(filepath.Ext(filename))
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	h := c.Response().Header()
	h.Set(echo.HeaderContentType, contentType)
	h.Set(echo.HeaderContentDisposition, fmt.Sprintf(`attachment; filename="%s"`, quoteEscaper.Replace(filename)))
	h.Set("X-Content-Type-Options", "nosniff")
	c.Response().WriteHeader(http.StatusOK)
	_, err := io.Copy(app.IdleWriter(c, a.Cfg.BodyIdleTimeout), src)
	return err
}
