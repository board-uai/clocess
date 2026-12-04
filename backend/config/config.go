// Package config reads the optional settings of the backend from the environment.
// Every variable is listed in the root .env.example. An empty variable means "use the default"
// written next to it here, so a fresh checkout runs without extra setup.
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	// HTTP server. There is deliberately no whole-request read timeout: uploads have no size cap,
	// so a large file may take hours. Slow clients are cut by the header timeout and by the
	// per-read idle deadline on the upload body instead.
	ReadHeaderTimeout time.Duration // HTTP_READ_HEADER_TIMEOUT, default 10s
	IdleTimeout       time.Duration // HTTP_IDLE_TIMEOUT, default 120s
	BodyIdleTimeout   time.Duration // HTTP_BODY_IDLE_TIMEOUT, default 60s, max gap between two body reads

	// AppURL is where the frontend runs; used for links in emails and redirects after Google sign-in.
	AppURL string // APP_URL, default http://localhost:5173

	// Mail (Mailpit in local compose).
	SMTPHost     string // SMTP_HOST, empty disables mail (forgot password then only logs that mail is off)
	SMTPPort     int    // SMTP_PORT, default 1025
	SMTPUser     string // SMTP_USER, empty = no auth
	SMTPPassword string // SMTP_PASSWORD
	SMTPFrom     string // SMTP_FROM, default no-reply@clocess.local

	PasswordResetTTL time.Duration // PASSWORD_RESET_TTL, default 30m

	// Google sign-in. Empty client id disables it.
	GoogleClientID     string // GOOGLE_CLIENT_ID
	GoogleClientSecret string // GOOGLE_CLIENT_SECRET
	GoogleRedirectURL  string // GOOGLE_REDIRECT_URL, e.g. http://localhost:8000/api/user/google/callback

	// SSH dial timeout for paired servers.
	SSHDialTimeout time.Duration // SSH_DIAL_TIMEOUT, default 10s
}

// Load reads the environment. It returns an error for a value that is set but malformed,
// never for a missing one.
func Load(getenv func(string) string) (Config, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	var errs []error
	dur := func(key string, def time.Duration) time.Duration {
		v := getenv(key)
		if v == "" {
			return def
		}
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			errs = append(errs, fmt.Errorf("%s: invalid duration %q", key, v))
			return def
		}
		return d
	}
	str := func(key, def string) string {
		if v := getenv(key); v != "" {
			return v
		}
		return def
	}
	num := func(key string, def int) int {
		v := getenv(key)
		if v == "" {
			return def
		}
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			errs = append(errs, fmt.Errorf("%s: invalid number %q", key, v))
			return def
		}
		return n
	}

	c := Config{
		ReadHeaderTimeout:  dur("HTTP_READ_HEADER_TIMEOUT", 10*time.Second),
		IdleTimeout:        dur("HTTP_IDLE_TIMEOUT", 120*time.Second),
		BodyIdleTimeout:    dur("HTTP_BODY_IDLE_TIMEOUT", 60*time.Second),
		AppURL:             str("APP_URL", "http://localhost:5173"),
		SMTPHost:           getenv("SMTP_HOST"),
		SMTPPort:           num("SMTP_PORT", 1025),
		SMTPUser:           getenv("SMTP_USER"),
		SMTPPassword:       getenv("SMTP_PASSWORD"),
		SMTPFrom:           str("SMTP_FROM", "no-reply@clocess.local"),
		PasswordResetTTL:   dur("PASSWORD_RESET_TTL", 30*time.Minute),
		GoogleClientID:     getenv("GOOGLE_CLIENT_ID"),
		GoogleClientSecret: getenv("GOOGLE_CLIENT_SECRET"),
		GoogleRedirectURL:  getenv("GOOGLE_REDIRECT_URL"),
		SSHDialTimeout:     dur("SSH_DIAL_TIMEOUT", 10*time.Second),
	}
	if c.GoogleClientID != "" && (c.GoogleClientSecret == "" || c.GoogleRedirectURL == "") {
		errs = append(errs, fmt.Errorf("GOOGLE_CLIENT_ID is set but GOOGLE_CLIENT_SECRET or GOOGLE_REDIRECT_URL is empty"))
	}
	if len(errs) > 0 {
		return c, fmt.Errorf("config: %v", errs)
	}
	return c, nil
}
