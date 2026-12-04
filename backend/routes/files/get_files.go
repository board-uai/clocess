package files

import (
	"net/http"

	"github.com/board-uai/clocess/app"
	"github.com/labstack/echo/v5"
)

// GetAllUserFiles godoc
// @Summary      List the current user's files
// @Tags         files
// @Produce      json
// @Success      200  {object}  map[string]any
// @Failure      401  {object}  map[string]string  "invalid session"
// @Failure      500  {object}  map[string]string
// @Router       /file/get_all [get]
func GetAllUserFiles(a *app.App) echo.HandlerFunc {
	return func(c *echo.Context) error {
		userID := app.UserID(c)
		userFiles, err := a.Store.GetAllUserFiles(c.Request().Context(), userID)
		if err != nil {
			a.Log.Err(err).Int32("userID", userID).Msg("failed to get user files")
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to get user files")
		}
		return c.JSON(http.StatusOK, map[string]any{"files": userFiles})
	}
}
