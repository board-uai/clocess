package auth

import (
	"net/http"

	"github.com/board-uai/clocess/app"
	"github.com/labstack/echo/v5"
)

// GetUserInfo godoc
// @Summary      Get current user
// @Description  Resolves the session cookie and returns the logged-in user's id and email
// @Tags         auth
// @Produce      json
// @Success      200  {object}  map[string]any  "user_id, email"
// @Failure      401  {object}  map[string]string  "invalid session"
// @Failure      500  {object}  map[string]string
// @Router       /user/me [get]
func GetUserInfo(a *app.App) echo.HandlerFunc {
	return func(c *echo.Context) error {
		userID := app.UserID(c)
		email, err := a.Store.GetUserEmailById(c.Request().Context(), userID)
		if err != nil {
			a.Log.Err(err).Int32("userID", userID).Msg("failed to find email")
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to find email")
		}
		return c.JSON(http.StatusOK, map[string]any{"user_id": userID, "email": email})
	}
}
