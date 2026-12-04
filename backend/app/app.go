// Package app holds the dependencies every handler needs, so handlers can be tested with fakes.
package app

import (
	"context"

	"github.com/labstack/echo/v5"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"

	"github.com/board-uai/clocess/config"
	"github.com/board-uai/clocess/db/sqlc"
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
}

const userIDKey = "user_id"

// SetUserID is called by the session middleware.
func SetUserID(c *echo.Context, id int32) { c.Set(userIDKey, id) }

// UserID returns the id the session middleware stored. Only call it on routes behind RequireSession.
func UserID(c *echo.Context) int32 {
	id, _ := c.Get(userIDKey).(int32)
	return id
}
