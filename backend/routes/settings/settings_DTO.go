package settings

import (
	"net/http"

	"github.com/labstack/echo/v5"
)

type changeUserPasswordDTO struct {
	NewPassword string `json:"password"`
	OldPassword string `json:"old_password"`
}

func (c changeUserPasswordDTO) ValidateUserPassword() error {
	return ValidateNewPassword(c.NewPassword)
}

// ValidateNewPassword is the one password rule for register, change and reset.
func ValidateNewPassword(p string) error {
	if len(p) < 8 {
		return echo.NewHTTPError(http.StatusBadRequest, "password should be min 8 characters")
	}
	// bcrypt refuses anything longer
	if len(p) > 72 {
		return echo.NewHTTPError(http.StatusBadRequest, "password is too long")
	}
	return nil
}
