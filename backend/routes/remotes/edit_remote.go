package remotes

import (
	"net/http"

	"github.com/board-uai/clocess/app"
	"github.com/labstack/echo/v5"
)

func EditRemoteData(a *app.App) echo.HandlerFunc {
	return func(c *echo.Context) error {
		return echo.NewHTTPError(http.StatusNotImplemented, "not implemented")
	}
}
