package settings

import (
	"net/http"

	"github.com/board-uai/clocess/app"
	"github.com/board-uai/clocess/cache"
	"github.com/labstack/echo/v5"
	"golang.org/x/crypto/bcrypt"
)

type deleteAccountDTO struct {
	Password string `json:"password"`
}

// DeleteAccount godoc
// @Summary      Delete the current account for good
// @Description  Needs the current password. Removes the user, every paired server and its stored private key, reset tokens and the invite, then ends all sessions. Refused while a server still holds files uploaded through clocess.
// @Tags         settings
// @Accept       json
// @Param        body  body  deleteAccountDTO  true  "password"
// @Success      200  "account deleted"
// @Failure      401  {object}  map[string]string  "invalid session"
// @Failure      403  {object}  map[string]string  "password is wrong"
// @Failure      409  {object}  map[string]string  "servers still hold files"
// @Failure      500  {object}  map[string]string
// @Router       /user/settings/delete_account [post]
func DeleteAccount(a *app.App) echo.HandlerFunc {
	return func(c *echo.Context) error {
		var req deleteAccountDTO
		if err := c.Bind(&req); err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "invalid body")
		}
		ctx := c.Request().Context()
		userID := app.UserID(c)

		passHash, err := a.Store.GetUserPasswordHash(ctx, userID)
		if err != nil {
			a.Log.Err(err).Int32("userID", userID).Msg("failed to get password hash")
			return echo.NewHTTPError(http.StatusInternalServerError, "internal error")
		}
		if bcrypt.CompareHashAndPassword([]byte(passHash), []byte(req.Password)) != nil {
			return echo.NewHTTPError(http.StatusForbidden, "password is wrong; accounts made with Google set one through forgot password first")
		}

		files, err := a.Store.CountUserFiles(ctx, userID)
		if err != nil {
			a.Log.Err(err).Int32("userID", userID).Msg("failed to count files")
			return echo.NewHTTPError(http.StatusInternalServerError, "internal error")
		}
		if files > 0 {
			return echo.NewHTTPError(http.StatusConflict, "your servers still hold files uploaded through clocess; delete them first")
		}

		email, err := a.Store.GetUserEmailById(ctx, userID)
		if err != nil {
			a.Log.Err(err).Int32("userID", userID).Msg("failed to get email")
			return echo.NewHTTPError(http.StatusInternalServerError, "internal error")
		}
		if _, err := a.Store.DeleteUser(ctx, userID); err != nil {
			a.Log.Err(err).Int32("userID", userID).Msg("failed to delete user")
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to delete account")
		}
		if err := a.Store.DeleteInvitesByEmail(ctx, email); err != nil {
			a.Log.Err(err).Int32("userID", userID).Msg("failed to delete invite")
		}
		if err := cache.DeleteUserSessions(ctx, a.Redis, userID); err != nil {
			a.Log.Err(err).Int32("userID", userID).Msg("failed to delete sessions of deleted user")
		}
		cache.ClearSessionCookie(c)
		a.Log.Info().Int32("userID", userID).Msg("account was deleted")
		return c.NoContent(http.StatusOK)
	}
}
