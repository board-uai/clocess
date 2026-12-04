// Package app holds the dependencies every handler needs, so handlers can be tested with fakes.
package app

import (
	"context"
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"
	"golang.org/x/oauth2"

	"github.com/board-uai/clocess/config"
	"github.com/board-uai/clocess/db/sqlc"
	"github.com/board-uai/clocess/mail"
	"github.com/board-uai/clocess/netguard"
	"github.com/board-uai/clocess/sshconn"
	"github.com/board-uai/clocess/storage"
)

// Store is the subset of the sqlc queries the handlers use; *sqlc.Queries implements it.
type Store interface {
	CreateUser(ctx context.Context, arg sqlc.CreateUserParams) (int32, error)
	GetUserByEmail(ctx context.Context, email string) (sqlc.User, error)
	GetUserEmailById(ctx context.Context, id int32) (string, error)
	GetUserPasswordHash(ctx context.Context, id int32) (string, error)
	ChangeUserPassword(ctx context.Context, arg sqlc.ChangeUserPasswordParams) error
	DeactivateUser(ctx context.Context, id int32) error
	DeleteUser(ctx context.Context, id int32) (int64, error)
	CountUserFiles(ctx context.Context, userID int32) (int64, error)

	CreateUserWithInvite(ctx context.Context, arg sqlc.CreateUserWithInviteParams) (int32, error)
	DeleteInvitesByEmail(ctx context.Context, email string) error
	CreatePasswordReset(ctx context.Context, arg sqlc.CreatePasswordResetParams) error
	ConsumePasswordReset(ctx context.Context, tokenHash []byte) (int32, error)
	DeletePasswordResetsForUser(ctx context.Context, userID int32) error

	GetAllUserFiles(ctx context.Context, userID int32) ([]sqlc.GetAllUserFilesRow, error)
	GetUserFile(ctx context.Context, arg sqlc.GetUserFileParams) (sqlc.GetUserFileRow, error)
	GetNextFileID(ctx context.Context) (int32, error)
	CreateFileRecord(ctx context.Context, arg sqlc.CreateFileRecordParams) (int32, error)
	DeleteFile(ctx context.Context, arg sqlc.DeleteFileParams) (string, error)

	CreateRemote(ctx context.Context, arg sqlc.CreateRemoteParams) (int32, error)
	CreateRemoteSecret(ctx context.Context, arg sqlc.CreateRemoteSecretParams) (int32, error)
	GetUserRemotes(ctx context.Context, userID int32) ([]sqlc.GetUserRemotesRow, error)
	GetRemoteConnection(ctx context.Context, arg sqlc.GetRemoteConnectionParams) (sqlc.GetRemoteConnectionRow, error)
	DeactivateUserRemote(ctx context.Context, arg sqlc.DeactivateUserRemoteParams) (int64, error)
	DeleteUserRemote(ctx context.Context, arg sqlc.DeleteUserRemoteParams) (int64, error)
	GetRemoteUsage(ctx context.Context, arg sqlc.GetRemoteUsageParams) (sqlc.GetRemoteUsageRow, error)
	SetRemoteQuota(ctx context.Context, arg sqlc.SetRemoteQuotaParams) (int64, error)
}

type App struct {
	Log       *zerolog.Logger
	Redis     *redis.Client
	Store     Store
	MasterKey []byte
	Cfg       config.Config
	Guard     *netguard.Guard
	SSH       sshconn.Dialer
	Storage   *storage.Storage
	Mailer    mail.Mailer

	// Google sign-in; OAuth is nil when GOOGLE_CLIENT_ID is empty.
	OAuth       *oauth2.Config
	UserInfoURL string
	HTTPClient  *http.Client
}

// Google's published OAuth 2.0 / OpenID Connect endpoints.
const (
	GoogleAuthURL     = "https://accounts.google.com/o/oauth2/v2/auth"
	GoogleTokenURL    = "https://oauth2.googleapis.com/token"
	GoogleUserInfoURL = "https://openidconnect.googleapis.com/v1/userinfo"
)

// GoogleOAuth builds the client config, nil when Google sign-in is not configured.
func GoogleOAuth(cfg config.Config) *oauth2.Config {
	if cfg.GoogleClientID == "" {
		return nil
	}
	return &oauth2.Config{
		ClientID:     cfg.GoogleClientID,
		ClientSecret: cfg.GoogleClientSecret,
		RedirectURL:  cfg.GoogleRedirectURL,
		Scopes:       []string{"openid", "email"},
		Endpoint:     oauth2.Endpoint{AuthURL: GoogleAuthURL, TokenURL: GoogleTokenURL, AuthStyle: oauth2.AuthStyleInParams},
	}
}

const userIDKey = "user_id"

// SetUserID is called by the session middleware.
func SetUserID(c *echo.Context, id int32) { c.Set(userIDKey, id) }

// UserID returns the id the session middleware stored. Only call it on routes behind RequireSession.
func UserID(c *echo.Context) int32 {
	id, _ := c.Get(userIDKey).(int32)
	return id
}
