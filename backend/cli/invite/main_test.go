package main

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/board-uai/clocess/db/sqlc"
)

type recordStore struct{ got []sqlc.CreateInviteParams }

func (r *recordStore) CreateInvite(_ context.Context, arg sqlc.CreateInviteParams) (int32, error) {
	r.got = append(r.got, arg)
	return int32(len(r.got)), nil
}

func TestRunInvite(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name    string
		args    []string
		wantErr bool
		email   string
		expiry  time.Time
	}{
		{"plain", []string{"-email", "Friend@Example.com "}, false, "friend@example.com", time.Time{}},
		{"with expiry", []string{"-email", "a@b.io", "-expires", "48h"}, false, "a@b.io", now.Add(48 * time.Hour)},
		{"missing email", nil, true, "", time.Time{}},
		{"display name", []string{"-email", "Bob <bob@x.io>"}, true, "", time.Time{}},
		{"negative expiry", []string{"-email", "a@b.io", "-expires", "-1h"}, true, "", time.Time{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &recordStore{}
			var out bytes.Buffer
			err := run(tc.args, &out, func(context.Context) (inviteStore, func(), error) { return store, func() {}, nil }, func() time.Time { return now })
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr {
				if len(store.got) != 0 {
					t.Fatal("invalid input reached the store")
				}
				return
			}
			if len(store.got) != 1 || store.got[0].Email != tc.email {
				t.Fatalf("stored %+v", store.got)
			}
			if got := store.got[0].ExpiresAt; got.Valid != !tc.expiry.IsZero() || (got.Valid && !got.Time.Equal(tc.expiry)) {
				t.Fatalf("expiry %+v, want %v", got, tc.expiry)
			}
		})
	}
}
