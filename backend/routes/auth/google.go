package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/board-uai/clocess/app"
	"github.com/board-uai/clocess/db/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"
	"github.com/redis/go-redis/v9"
	"golang.org/x/oauth2"
)

const (
	oauthStateCookie = "oauth_state"
	oauthStateTTL    = 10 * time.Minute
	oauthCookiePath  = "/api/user/google"
	// googleNoPassword is stored as password_hash for accounts created through Google;
	// it is not a bcrypt hash, so password login always fails until the user sets one
	// through forgot password.
	googleNoPassword = "!google"
)

func oauthStateKey(state string) string { return "oauth_state:" + state }

func setStateCookie(c *echo.Context, value string, maxAge int) {
	c.SetCookie(&http.Cookie{
		Name:     oauthStateCookie,
		Value:    value,
		Path:     oauthCookiePath,
		MaxAge:   maxAge,
		HttpOnly: true,
		// browsers treat http://localhost as a secure context, so this works in local dev
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
}

// GoogleStart godoc
// @Summary      Start Google sign-in
// @Description  Redirects to Google with state (bound to a cookie) and a PKCE S256 challenge.
// @Tags         auth
// @Success      302
// @Failure      404  {object}  map[string]string  "google sign-in is not configured"
// @Router       /user/google/start [get]
func GoogleStart(a *app.App) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if a.OAuth == nil {
			return echo.NewHTTPError(http.StatusNotFound, "google sign-in is not configured")
		}
		raw := make([]byte, 32)
		if _, err := rand.Read(raw); err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "internal error")
		}
		state := base64.RawURLEncoding.EncodeToString(raw)
		verifier := oauth2.GenerateVerifier()
		if err := a.Redis.Set(c.Request().Context(), oauthStateKey(state), verifier, oauthStateTTL).Err(); err != nil {
			a.Log.Err(err).Msg("failed to store oauth state")
			return echo.NewHTTPError(http.StatusInternalServerError, "internal error")
		}
		setStateCookie(c, state, int(oauthStateTTL.Seconds()))
		return c.Redirect(http.StatusFound, a.OAuth.AuthCodeURL(state,
			oauth2.S256ChallengeOption(verifier),
			oauth2.SetAuthURLParam("prompt", "select_account")))
	}
}

type googleUserInfo struct {
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
}

// GoogleCallback godoc
// @Summary      Google sign-in callback
// @Description  Checks state, exchanges the code with the PKCE verifier and signs in an existing or invited email. Always redirects to the app; errors go in ?error=.
// @Tags         auth
// @Success      302
// @Router       /user/google/callback [get]
func GoogleCallback(a *app.App) echo.HandlerFunc {
	return func(c *echo.Context) error {
		appURL := strings.TrimRight(a.Cfg.AppURL, "/")
		fail := func(code string) error {
			return c.Redirect(http.StatusFound, appURL+"/login?error="+url.QueryEscape(code))
		}
		if a.OAuth == nil {
			return echo.NewHTTPError(http.StatusNotFound, "google sign-in is not configured")
		}
		ctx := c.Request().Context()
		state := c.QueryParam("state")
		cookie, err := c.Cookie(oauthStateCookie)
		setStateCookie(c, "", -1)
		if err != nil || state == "" || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(state)) != 1 {
			return fail("invalid_state")
		}
		verifier, err := a.Redis.GetDel(ctx, oauthStateKey(state)).Result()
		if err != nil {
			if !errors.Is(err, redis.Nil) {
				a.Log.Err(err).Msg("oauth state lookup failed")
			}
			return fail("invalid_state")
		}
		if c.QueryParam("error") != "" || c.QueryParam("code") == "" {
			return fail("cancelled")
		}

		info, err := fetchGoogleUser(ctx, a, c.QueryParam("code"), verifier)
		if err != nil {
			a.Log.Info().Err(err).Msg("google sign-in failed")
			return fail("google_failed")
		}
		if !info.EmailVerified {
			return fail("email_not_verified")
		}
		email := strings.ToLower(strings.TrimSpace(info.Email))
		if (userAuthDTO{Email: email}).validateEmail() != nil {
			return fail("google_failed")
		}

		var userID int32
		user, err := a.Store.GetUserByEmail(ctx, email)
		switch {
		case err == nil:
			if !user.Active {
				return fail("deactivated")
			}
			userID = user.ID
		case errors.Is(err, pgx.ErrNoRows):
			// a new account still needs an invite, exactly like password signup
			userID, err = a.Store.CreateUserWithInvite(ctx, sqlc.CreateUserWithInviteParams{Email: email, PasswordHash: googleNoPassword})
			if errors.Is(err, pgx.ErrNoRows) {
				return fail("not_invited")
			}
			if err != nil {
				a.Log.Err(err).Msg("failed to create google user")
				return fail("google_failed")
			}
			a.Log.Info().Int32("userID", userID).Msg("user was created through google")
		default:
			a.Log.Err(err).Msg("failed to find user")
			return fail("google_failed")
		}

		if err := replaceSession(c, a, userID); err != nil {
			return fail("session_failed")
		}
		return c.Redirect(http.StatusFound, appURL+"/")
	}
}

func fetchGoogleUser(ctx context.Context, a *app.App, code, verifier string) (googleUserInfo, error) {
	var info googleUserInfo
	client := a.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	ctx = context.WithValue(ctx, oauth2.HTTPClient, client)
	tok, err := a.OAuth.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return info, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.UserInfoURL, nil)
	if err != nil {
		return info, err
	}
	tok.SetAuthHeader(req)
	resp, err := client.Do(req)
	if err != nil {
		return info, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return info, errors.New("userinfo status " + resp.Status)
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&info)
	return info, err
}
