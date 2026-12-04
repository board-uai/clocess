package files

import (
	"bufio"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"

	"github.com/board-uai/clocess/app"
	"github.com/board-uai/clocess/db/sqlc"
	"github.com/board-uai/clocess/storage"
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"
)

// nextFilePart streams the multipart body and returns the "file" part without buffering it.
// Parts before it are skipped; the file must be the part named "file".
func nextFilePart(c *echo.Context, a *app.App) (*multipart.Part, error) {
	mediaType, params, err := mime.ParseMediaType(c.Request().Header.Get(echo.HeaderContentType))
	if err != nil || mediaType != "multipart/form-data" || params["boundary"] == "" {
		return nil, echo.NewHTTPError(http.StatusBadRequest, "expected multipart/form-data")
	}
	mr := multipart.NewReader(app.IdleBody(c, a.Cfg.BodyIdleTimeout), params["boundary"])
	for {
		part, err := mr.NextPart()
		if err != nil {
			return nil, echo.NewHTTPError(http.StatusBadRequest, "missing file part")
		}
		if part.FormName() == "file" && part.FileName() != "" {
			return part, nil
		}
		_ = part.Close()
	}
}

// UploadUserFile godoc
// @Summary      Upload a file (streamed, no size cap)
// @Tags         files
// @Accept       multipart/form-data
// @Produce      json
// @Param        remote_id  query     int   true  "target remote id"
// @Param        file       formData  file  true  "file to upload"
// @Success      200   {object}  map[string]any
// @Failure      400   {object}  map[string]string
// @Failure      401   {object}  map[string]string
// @Failure      403   {object}  map[string]string
// @Failure      500   {object}  map[string]string
// @Router       /file/upload [post]
func UploadUserFile(a *app.App) echo.HandlerFunc {
	return func(c *echo.Context) error {
		ctx := c.Request().Context()
		userID := app.UserID(c)
		remoteID, err := strconv.ParseInt(c.QueryParam("remote_id"), 10, 32)
		if err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "invalid remote_id")
		}

		// verifies the remote belongs to the user and still has a key
		remoteInfo, err := a.Store.GetRemoteConnection(ctx, sqlc.GetRemoteConnectionParams{ID: int32(remoteID), UserID: userID})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return echo.NewHTTPError(http.StatusForbidden, "forbidden")
			}
			a.Log.Err(err).Int64("remote_id", remoteID).Msg("failed to verify user access to server")
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to verify server access")
		}

		remaining, err := remainingQuota(c, a, remoteInfo)
		if err != nil {
			return err
		}

		part, err := nextFilePart(c, a)
		if err != nil {
			return err
		}
		defer func() { _ = part.Close() }()
		filename := part.FileName()

		counted := &storage.QuotaReader{R: part, Remaining: remaining}
		src := bufio.NewReader(counted)
		fileType := detectFileType(src)

		fileID, err := a.Store.GetNextFileID(ctx)
		if err != nil {
			a.Log.Err(err).Msg("failed to get file_id")
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to get file_id")
		}
		filePath, err := a.Storage.Save(storage.NewRemoteConnection(userID, remoteInfo), int(fileID), filename, src)
		if err != nil {
			if errors.Is(err, storage.ErrQuotaExceeded) {
				return quotaExceeded()
			}
			a.Log.Err(err).Int32("file_id", fileID).Msg("failed to save file")
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to save file")
		}
		if _, err = a.Store.CreateFileRecord(ctx, sqlc.CreateFileRecordParams{
			ID:        fileID,
			UserID:    userID,
			Filename:  filename,
			FileType:  fileType,
			DiskPath:  filePath,
			RemoteID:  remoteInfo.ID,
			SizeBytes: counted.N,
		}); err != nil {
			a.Log.Err(err).Int32("file_id", fileID).Msg("failed to write record about new file")
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to write record about new file")
		}
		return c.JSON(http.StatusOK, map[string]any{"file_id": fileID})
	}
}

func quotaExceeded() error {
	return echo.NewHTTPError(http.StatusRequestEntityTooLarge, "upload exceeds the server's quota; free space or raise the quota")
}

// remainingQuota is how many bytes may still be stored on the remote. Parallel uploads to one
// server are each checked against the same snapshot, so they can overshoot together.
func remainingQuota(c *echo.Context, a *app.App, remote sqlc.GetRemoteConnectionRow) (int64, error) {
	if !remote.QuotaBytes.Valid {
		return 0, echo.NewHTTPError(http.StatusConflict, "this server has no quota yet; set one with edit_remote")
	}
	usage, err := a.Store.GetRemoteUsage(c.Request().Context(), sqlc.GetRemoteUsageParams{ID: remote.ID, UserID: app.UserID(c)})
	if err != nil {
		a.Log.Err(err).Int32("remote_id", remote.ID).Msg("failed to read remote usage")
		return 0, echo.NewHTTPError(http.StatusInternalServerError, "internal error")
	}
	remaining := remote.QuotaBytes.Int64 - usage.UsedBytes
	if remaining <= 0 {
		return 0, quotaExceeded()
	}
	return remaining, nil
}

// detectFileType sniffs the first 512 bytes without consuming them.
func detectFileType(src *bufio.Reader) string {
	head, err := src.Peek(512)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, bufio.ErrBufferFull) {
		return "other"
	}
	return mapMimeToCategory(http.DetectContentType(head))
}

func mapMimeToCategory(mime string) string {
	switch {
	case strings.HasPrefix(mime, "image/"):
		return "image"
	case strings.HasPrefix(mime, "video/"):
		return "video"
	case strings.HasPrefix(mime, "audio/"):
		return "audio"
	case mime == "application/pdf", mime == "application/msword", strings.HasPrefix(mime, "text/"):
		return "document"
	default:
		return "other"
	}
}
