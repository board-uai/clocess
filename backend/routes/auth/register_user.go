package auth

import (
	"errors"
	"net/http"

	"github.com/board-uai/clocess/app"
	"github.com/board-uai/clocess/cache"
	"github.com/board-uai/clocess/db/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/labstack/echo/v5"
	"golang.org/x/crypto/bcrypt"
)

// RegisterUser godoc
// @Summary      Register a new user
// @Description  Creates a user account and starts a session. Invite-only: the email needs an unused invite (cli/invite).
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        body  body      userAuthDTO true  "email + password (min 8 chars)"
// @Success      201   {object}  map[string]any
// @Failure      400   {object}  map[string]string  "invalid body / invalid email / password too short / too long"
// @Failure      403   {object}  map[string]string  "no valid invite"
// @Failure      409   {object}  map[string]string  "email already registered"
// @Failure      500   {object}  map[string]string
// @Router       /user/create [post]
func RegisterUser(a *app.App) echo.HandlerFunc {
	return func(c *echo.Context) error {
		userData, err := bindUserAuth(c)
		if err != nil {
			return err
		}
		if err := userData.ValidateRegister(); err != nil {
			return err
		}

		hash, err := bcrypt.GenerateFromPassword([]byte(userData.Password), bcrypt.DefaultCost)
		if err != nil {
			a.Log.Err(err).Msg("failed to hash the password")
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to hash the password")
		}

		id, err := a.Store.CreateUserWithInvite(c.Request().Context(), sqlc.CreateUserWithInviteParams{
			Email:        userData.Email,
			PasswordHash: string(hash),
		})
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return echo.NewHTTPError(http.StatusConflict, "email already registered")
			}
			if errors.Is(err, pgx.ErrNoRows) {
				// the invite of a registered email is already used; keep the old 409 answer for it
				if _, lookupErr := a.Store.GetUserByEmail(c.Request().Context(), userData.Email); lookupErr == nil {
					return echo.NewHTTPError(http.StatusConflict, "email already registered")
				}
				return echo.NewHTTPError(http.StatusForbidden, "signups are invite-only: this email has no valid invite")
			}
			a.Log.Err(err).Msg("failed to create user")
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to create user")
		}
		a.Log.Info().Int32("userID", id).Msg("user was successfully created")

		if err := cache.CreateSession(c, a.Redis, id, a.Log); err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to create session")
		}

		return c.JSON(http.StatusCreated, map[string]any{"id": id})
	}
}
