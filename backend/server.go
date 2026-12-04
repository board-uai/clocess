package main

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/board-uai/clocess/app"
	"github.com/board-uai/clocess/cache"
	"github.com/board-uai/clocess/config"
	"github.com/board-uai/clocess/db"
	"github.com/board-uai/clocess/db/sqlc"
	_ "github.com/board-uai/clocess/docs"
	"github.com/board-uai/clocess/netguard"
	"github.com/board-uai/clocess/routes"
	"github.com/board-uai/clocess/sshconn"
	"github.com/board-uai/clocess/storage"
	"github.com/board-uai/clocess/utils"
)

// @title clocess backend API
// @version 1.0
// @description This is an API for clocess project
// @BasePath /api

func main() {
	env := utils.NewEnv(&utils.AppLogger, ".env")
	masterKeyB64 := env.Get("REMOTE_MASTER_KEY")
	masterKey, err := base64.StdEncoding.DecodeString(masterKeyB64)
	if err != nil || len(masterKey) != 32 {
		utils.AppLogger.Fatal().Msg("invalid REMOTE_MASTER_KEY")
	}
	cfg, err := config.Load(nil)
	if err != nil {
		utils.AppLogger.Fatal().Err(err).Msg("invalid configuration")
	}

	if err := db.Connect(context.Background(), env, &utils.DBLogger); err != nil {
		utils.AppLogger.Err(err).Msg("failed to connect to db")
		panic(err)
	}
	defer db.Pool.Close()

	redisClient := cache.NewRedis(env, &utils.RedisLogger)
	guard := netguard.New()

	a := &app.App{
		Log:       &utils.ApiLogger,
		Redis:     redisClient,
		Store:     sqlc.New(db.Pool),
		MasterKey: masterKey,
		Cfg:       cfg,
		Guard:     guard,
		SSH:       sshconn.Dialer{Control: guard.DialControl, Timeout: cfg.SSHDialTimeout},
		Storage:   &storage.Storage{Logger: &utils.StorageLogger},
	}

	e := echo.New()
	routes.SetupRoutes(e.Group("/api"), a)

	srv := newServer(":8080", e, cfg)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		utils.AppLogger.Fatal().Err(err).Msg("failed to start backend")
	}
}

// newServer sets the header and idle timeouts. ReadTimeout and WriteTimeout stay 0 on purpose:
// they cover the whole body, which would cut large uploads and downloads. Slow bodies are
// handled by the per-read idle deadline in app.IdleBody / app.IdleWriter instead.
func newServer(addr string, h http.Handler, cfg config.Config) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		IdleTimeout:       cfg.IdleTimeout,
		MaxHeaderBytes:    1 << 20,
	}
}
