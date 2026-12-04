// Command invite lets an admin invite an email address (signups are invite-only).
//
//	cd backend && go run ./cli/invite -email friend@example.com [-expires 168h]
//
// It reads the same DB_* variables as the backend (from the environment or backend/.env).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/mail"
	"os"
	"strings"
	"time"

	"github.com/board-uai/clocess/db"
	"github.com/board-uai/clocess/db/sqlc"
	"github.com/board-uai/clocess/utils"
	"github.com/jackc/pgx/v5/pgtype"
)

type inviteStore interface {
	CreateInvite(ctx context.Context, arg sqlc.CreateInviteParams) (int32, error)
}

func main() {
	err := run(os.Args[1:], os.Stdout, func(ctx context.Context) (inviteStore, func(), error) {
		env := utils.NewEnv(&utils.AppLogger, ".env")
		if err := db.Connect(ctx, env, &utils.DBLogger); err != nil {
			return nil, nil, err
		}
		return sqlc.New(db.Pool), db.Pool.Close, nil
	}, time.Now)
	if err != nil {
		fmt.Fprintln(os.Stderr, "invite:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer, open func(context.Context) (inviteStore, func(), error), now func() time.Time) error {
	fs := flag.NewFlagSet("invite", flag.ContinueOnError)
	fs.SetOutput(out)
	email := fs.String("email", "", "email address to invite (required)")
	expires := fs.Duration("expires", 0, "how long the invite stays valid, e.g. 168h; 0 = no expiry")
	if err := fs.Parse(args); err != nil {
		return err
	}
	addr := strings.ToLower(strings.TrimSpace(*email))
	parsed, err := mail.ParseAddress(addr)
	if addr == "" || err != nil || parsed.Address != addr {
		return errors.New("-email must be a plain address like friend@example.com")
	}
	if *expires < 0 {
		return errors.New("-expires must not be negative")
	}

	ctx := context.Background()
	store, closeFn, err := open(ctx)
	if err != nil {
		return err
	}
	defer closeFn()

	params := sqlc.CreateInviteParams{Email: addr}
	if *expires > 0 {
		params.ExpiresAt = pgtype.Timestamptz{Time: now().Add(*expires), Valid: true}
	}
	if _, err := store.CreateInvite(ctx, params); err != nil {
		return err
	}
	if params.ExpiresAt.Valid {
		fmt.Fprintf(out, "invited %s until %s\n", addr, params.ExpiresAt.Time.UTC().Format(time.RFC3339))
	} else {
		fmt.Fprintf(out, "invited %s (no expiry)\n", addr)
	}
	return nil
}
