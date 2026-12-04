package auth

import (
	"errors"
	"net/http"

	"github.com/board-uai/clocess/app"
	"github.com/board-uai/clocess/cache"
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"
	"golang.org/x/crypto/bcrypt"
)

// dummyHash keeps a login for an unknown email as slow as one with a wrong password
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("timing-equaliser"), bcrypt.DefaultCost)

// LoginUser godoc
// @Summary      Log in
// @Description  Verifies credentials and starts a new session, a deactivated account is refused
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        body  body      userAuthDTO  true  "email + password"
// @Success      200   {object}  map[string]any
// @Failure      400   {object}  map[string]string
// @Failure      401   {object}  map[string]string  "invalid credentials"
// @Failure      403   {object}  map[string]string  "this account is deactivated"
// @Failure      500   {object}  map[string]string
// @Router       /user/login [post]
func LoginUser(a *app.App) echo.HandlerFunc {
	return func(c *echo.Context) error {
		userData, err := bindUserAuth(c)
		if err != nil {
			return err
		}
		if err := userData.ValidateLogin(); err != nil {
			return err
		}

		ctx := c.Request().Context()
		user, err := a.Store.GetUserByEmail(ctx, userData.Email)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(userData.Password))
				return echo.NewHTTPError(http.StatusUnauthorized, "invalid credentials")
			}
			a.Log.Err(err).Msg("failed to find user")
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to find user")
		}

		if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(userData.Password)); err != nil {
			a.Log.Info().Int32("userID", user.ID).Msg("failed login attempt")
			return echo.NewHTTPError(http.StatusUnauthorized, "invalid credentials")
		}

		if !user.Active {
			return echo.NewHTTPError(http.StatusForbidden, "this account is deactivated")
		}
		a.Log.Info().Int32("userID", user.ID).Msg("user logged in")

		if err := replaceSession(c, a, user.ID); err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"id": user.ID})
	}
}

// replaceSession drops the browser's previous session (fixation) and starts a new one.
func replaceSession(c *echo.Context, a *app.App, userID int32) error {
	ctx := c.Request().Context()
	if cookie, err := c.Cookie("session_id"); err == nil {
		if err := cache.DeleteSessionByID(ctx, a.Redis, cookie.Value); err != nil {
			a.Log.Err(err).Msg("failed to delete previous session")
		}
	}
	if err := cache.CreateSession(c, a.Redis, userID, a.Log); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to create session")
	}
	return nil
}
