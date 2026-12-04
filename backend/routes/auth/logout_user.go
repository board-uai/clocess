package auth

import (
	"net/http"

	"github.com/board-uai/clocess/app"
	"github.com/board-uai/clocess/cache"
	"github.com/labstack/echo/v5"
)

// LogoutUser godoc
// @Summary      Log out
// @Description  Deletes the current session
// @Tags         auth
// @Success      200  "session deleted"
// @Failure      500  {object}  map[string]string
// @Router       /user/logout [post]
func LogoutUser(a *app.App) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if err := cache.DeleteSession(c, a.Redis, a.Log); err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to delete user session")
		}
		return c.NoContent(http.StatusOK)
	}
}
