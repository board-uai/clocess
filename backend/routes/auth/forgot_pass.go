package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/board-uai/clocess/app"
	"github.com/board-uai/clocess/cache"
	"github.com/board-uai/clocess/db/sqlc"
	"github.com/board-uai/clocess/routes/settings"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v5"
	"golang.org/x/crypto/bcrypt"
)

type forgotPasswordDTO struct {
	Email string `json:"email"`
}

type resetPasswordDTO struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

// mailTimeout bounds the background send so a hung SMTP server does not pile up goroutines.
const mailTimeout = 30 * time.Second

func hashResetToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// ForgotPassword godoc
// @Summary      Email a single-use password reset link
// @Description  Always answers 200 so the response does not reveal whether the email has an account. The mail is sent in the background.
// @Tags         auth
// @Accept       json
// @Param        body  body  forgotPasswordDTO  true  "email"
// @Success      200
// @Failure      400  {object}  map[string]string  "invalid email"
// @Router       /user/forgot_password [post]
func ForgotPassword(a *app.App) echo.HandlerFunc {
	return func(c *echo.Context) error {
		var req forgotPasswordDTO
		if err := c.Bind(&req); err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "invalid body")
		}
		if err := (userAuthDTO{Email: req.Email}).validateEmail(); err != nil {
			return err
		}
		ctx := c.Request().Context()

		user, err := a.Store.GetUserByEmail(ctx, req.Email)
		if err != nil {
			if !errors.Is(err, pgx.ErrNoRows) {
				a.Log.Err(err).Msg("forgot password: user lookup failed")
			}
			return c.NoContent(http.StatusOK)
		}
		if !user.Active {
			return c.NoContent(http.StatusOK)
		}

		raw := make([]byte, 32)
		if _, err := rand.Read(raw); err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "internal error")
		}
		token := base64.RawURLEncoding.EncodeToString(raw)
		if err := a.Store.CreatePasswordReset(ctx, sqlc.CreatePasswordResetParams{
			UserID:    user.ID,
			TokenHash: hashResetToken(token),
			ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(a.Cfg.PasswordResetTTL), Valid: true},
		}); err != nil {
			a.Log.Err(err).Int32("userID", user.ID).Msg("failed to store password reset")
			return c.NoContent(http.StatusOK)
		}

		link := strings.TrimRight(a.Cfg.AppURL, "/") + "/reset-password?token=" + url.QueryEscape(token)
		body := "Someone asked to reset the password of your clocess account.\n\n" +
			"Open this link to choose a new password. It works once and expires in " + a.Cfg.PasswordResetTTL.String() + ":\n\n" +
			link + "\n\nIf this was not you, ignore this email; your password stays the same.\n"
		go func(userID int32, to string) {
			ctx, cancel := context.WithTimeout(context.Background(), mailTimeout)
			defer cancel()
			if err := a.Mailer.Send(ctx, to, "Reset your clocess password", body); err != nil {
				a.Log.Err(err).Int32("userID", userID).Msg("failed to send password reset mail")
			}
		}(user.ID, user.Email)
		return c.NoContent(http.StatusOK)
	}
}

// ResetPassword godoc
// @Summary      Set a new password with a reset token
// @Description  The token is single use and expires (PASSWORD_RESET_TTL). Ends every session of the account.
// @Tags         auth
// @Accept       json
// @Param        body  body  resetPasswordDTO  true  "token + password"
// @Success      200
// @Failure      400  {object}  map[string]string  "invalid or expired link / password rules"
// @Router       /user/reset_password [post]
func ResetPassword(a *app.App) echo.HandlerFunc {
	return func(c *echo.Context) error {
		var req resetPasswordDTO
		if err := c.Bind(&req); err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "invalid body")
		}
		if err := settings.ValidateNewPassword(req.Password); err != nil {
			return err
		}
		if req.Token == "" || len(req.Token) > 128 {
			return echo.NewHTTPError(http.StatusBadRequest, "invalid or expired link")
		}
		ctx := c.Request().Context()
		hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to hash the password")
		}
		// the lookup is by sha256 of the token, so no secret is compared byte by byte in Go
		userID, err := a.Store.ConsumePasswordReset(ctx, hashResetToken(req.Token))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return echo.NewHTTPError(http.StatusBadRequest, "invalid or expired link")
			}
			a.Log.Err(err).Msg("failed to consume password reset")
			return echo.NewHTTPError(http.StatusInternalServerError, "internal error")
		}
		if err := a.Store.ChangeUserPassword(ctx, sqlc.ChangeUserPasswordParams{PasswordHash: string(hash), ID: userID}); err != nil {
			a.Log.Err(err).Int32("userID", userID).Msg("failed to set new password")
			return echo.NewHTTPError(http.StatusInternalServerError, "internal error")
		}
		if err := a.Store.DeletePasswordResetsForUser(ctx, userID); err != nil {
			a.Log.Err(err).Int32("userID", userID).Msg("failed to drop other reset tokens")
		}
		if err := cache.DeleteUserSessions(ctx, a.Redis, userID); err != nil {
			a.Log.Err(err).Int32("userID", userID).Msg("failed to end sessions after reset")
		}
		a.Log.Info().Int32("userID", userID).Msg("password was reset")
		return c.NoContent(http.StatusOK)
	}
}
