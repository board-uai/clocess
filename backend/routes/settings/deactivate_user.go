package settings

import (
	"net/http"

	"github.com/board-uai/clocess/app"
	"github.com/board-uai/clocess/cache"
	"github.com/labstack/echo/v5"
)

// DeactivateUser godoc
// @Summary      Deactivate the current account
// @Tags         settings
// @Success      200  "account deactivated"
// @Failure      401  {object}  map[string]string  "invalid session"
// @Failure      500  {object}  map[string]string
// @Router       /user/settings/deactivate [post]
func DeactivateUser(a *app.App) echo.HandlerFunc {
	return func(c *echo.Context) error {
		ctx := c.Request().Context()
		userID := app.UserID(c)
		if err := a.Store.DeactivateUser(ctx, userID); err != nil {
			a.Log.Err(err).Int32("userID", userID).Msg("failed to deactivate user")
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to change status of user")
		}
		if err := cache.DeleteUserSessions(ctx, a.Redis, userID); err != nil {
			a.Log.Err(err).Int32("userID", userID).Msg("failed to delete user sessions")
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to delete user session")
		}
		cache.ClearSessionCookie(c)
		a.Log.Info().Int32("userID", userID).Msg("user was deactivated")
		return c.NoContent(http.StatusOK)
	}
}
