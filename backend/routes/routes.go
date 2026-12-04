package routes

import (
	"github.com/board-uai/clocess/app"
	"github.com/board-uai/clocess/middleware"
	"github.com/board-uai/clocess/routes/auth"
	"github.com/board-uai/clocess/routes/files"
	"github.com/board-uai/clocess/routes/remotes"
	"github.com/board-uai/clocess/routes/settings"
	"github.com/labstack/echo/v5"
	httpSwagger "github.com/swaggo/http-swagger"
)

// SetupRoutes registers every endpoint. Routes that act on an account go through RequireSession,
// which answers 401 before the handler runs; only the public auth endpoints are outside it.
func SetupRoutes(api *echo.Group, a *app.App) {
	session := middleware.RequireSession(a.Redis, a.Log)

	// /health/[endpoint]
	Group(api, "/health", func(r *echo.Group) {
		r.GET("/ping", Ping)
	})

	api.GET("/swagger/*", echo.WrapHandler(httpSwagger.WrapHandler))

	// /user/[endpoint], public
	Group(api, "/user", func(r *echo.Group) {
		r.POST("/create", auth.RegisterUser(a))
		r.POST("/login", auth.LoginUser(a))
		r.POST("/logout", auth.LogoutUser(a))
		r.POST("/forgot_password", auth.ForgotPassword(a))
		r.POST("/reset_password", auth.ResetPassword(a))
		r.GET("/google/start", auth.GoogleStart(a))
		r.GET("/google/callback", auth.GoogleCallback(a))

		r.GET("/me", auth.GetUserInfo(a), session)

		// user/settings/[endpoint]
		Group(r, "/settings", func(r *echo.Group) {
			r.Use(session)
			r.POST("/deactivate", settings.DeactivateUser(a))
			r.PATCH("/change_password", settings.ChangeUserPassword(a))
			r.POST("/delete_account", settings.DeleteAccount(a))
		})
	})

	// file/[endpoint]
	Group(api, "/file", func(r *echo.Group) {
		r.Use(session)
		r.GET("/get_all", files.GetAllUserFiles(a))
		r.POST("/delete", files.DeleteFile(a))
		r.POST("/upload", files.UploadUserFile(a))
		r.GET("/download", files.DownloadUserFile(a))
	})

	// remote/[endpoint]
	Group(api, "/remote", func(r *echo.Group) {
		r.Use(session)
		r.GET("/get_key", remotes.GetPublicKey(a))
		r.GET("/get_remotes", remotes.GetAllUserRemotes(a))
		r.POST("/add_remote", remotes.AddUserRemote(a))
		r.POST("/check_connection", remotes.CheckConnection(a))
		r.POST("/edit_remote", remotes.EditRemoteData(a))
		r.POST("/remote_setup", remotes.RemoteSetUp(a))
		r.POST("/status", remotes.RemoteStatus(a))
		r.POST("/deactivate", remotes.DeactivateRemote(a))
		r.POST("/delete", remotes.DeleteRemote(a))
	})
}
