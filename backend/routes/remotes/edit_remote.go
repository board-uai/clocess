package remotes

import (
	"net/http"

	"github.com/board-uai/clocess/app"
	"github.com/board-uai/clocess/db/sqlc"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v5"
)

// EditRemoteData godoc
// @Summary      Set a server's quota
// @Description  Lowering it below what is already stored is allowed; further uploads are then refused.
// @Tags         remotes
// @Accept       json
// @Param        body  body  EditRemoteDTO  true  "remote_id + quota_bytes"
// @Success      200
// @Failure      400  {object}  map[string]string
// @Failure      401  {object}  map[string]string  "invalid session"
// @Failure      404  {object}  map[string]string
// @Router       /remote/edit_remote [post]
func EditRemoteData(a *app.App) echo.HandlerFunc {
	return func(c *echo.Context) error {
		var req EditRemoteDTO
		if err := c.Bind(&req); err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "bad request")
		}
		if req.QuotaBytes <= 0 {
			return echo.NewHTTPError(http.StatusBadRequest, "quota_bytes must be a positive number of bytes")
		}
		rows, err := a.Store.SetRemoteQuota(c.Request().Context(), sqlc.SetRemoteQuotaParams{
			ID: req.RemoteID, UserID: app.UserID(c), QuotaBytes: pgtype.Int8{Int64: req.QuotaBytes, Valid: true},
		})
		if err != nil {
			a.Log.Err(err).Int32("remote_id", req.RemoteID).Msg("failed to set quota")
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to set quota")
		}
		if rows == 0 {
			return echo.NewHTTPError(http.StatusNotFound, "remote not found")
		}
		return c.NoContent(http.StatusOK)
	}
}
