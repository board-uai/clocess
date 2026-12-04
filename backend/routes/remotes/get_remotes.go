package remotes

import (
	"net/http"

	"github.com/board-uai/clocess/app"
	"github.com/labstack/echo/v5"
)

// GetAllUserRemotes godoc
// @Summary      List the current user's connected remotes
// @Tags         remotes
// @Produce      json
// @Success      200  {object}  map[string]any
// @Failure      401  {object}  map[string]string  "invalid session"
// @Failure      500  {object}  map[string]string
// @Router       /remote/get_remotes [get]
func GetAllUserRemotes(a *app.App) echo.HandlerFunc {
	return func(c *echo.Context) error {
		userID := app.UserID(c)
		userRemotes, err := a.Store.GetUserRemotes(c.Request().Context(), userID)
		if err != nil {
			a.Log.Err(err).Int32("userID", userID).Msg("failed to get user remotes")
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to get user remotes")
		}
		return c.JSON(http.StatusOK, map[string]any{"remotes": userRemotes})
	}
}
