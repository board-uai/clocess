package remotes

import (
	"net/http"
	"time"

	"github.com/board-uai/clocess/app"
	"github.com/board-uai/clocess/cache"
	"github.com/board-uai/clocess/routes/remotes/utils"
	crypt "github.com/board-uai/clocess/utils"
	"github.com/labstack/echo/v5"
)

// pendingKeyTTL is how long a generated key pair waits in the session for add_remote.
const pendingKeyTTL = 10 * time.Minute

// GetPublicKey godoc
// @Summary      Generate a keypair for a new remote and return the public half
// @Description  The private key is encrypted with the master key and parked in the session for add_remote; the client only gets the public key.
// @Tags         remotes
// @Success      200  {object}  map[string]any  "publicClientKey"
// @Failure      401  {object}  map[string]string  "invalid session"
// @Failure      500  {object}  map[string]string
// @Router       /remote/get_key [get]
func GetPublicKey(a *app.App) echo.HandlerFunc {
	return func(c *echo.Context) error {
		privateClientKey, publicClientKey, err := utils.GenerateKeys(a.Log)
		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "internal error")
		}
		encryptedPrivateKey, err := crypt.EncryptMaster(a.MasterKey, privateClientKey)
		if err != nil {
			a.Log.Err(err).Msg("failed to encrypt private key")
			return echo.NewHTTPError(http.StatusInternalServerError, "internal error")
		}
		if err := cache.AddDataToSession(c, a.Redis, a.Log,
			map[string]string{"publicKey": string(publicClientKey), "privateKey": string(encryptedPrivateKey)},
			pendingKeyTTL,
		); err != nil {
			a.Log.Err(err).Msg("failed to stash pending private key")
			return echo.NewHTTPError(http.StatusInternalServerError, "internal error")
		}
		return c.JSON(http.StatusOK, map[string]any{"publicClientKey": string(publicClientKey)})
	}
}
