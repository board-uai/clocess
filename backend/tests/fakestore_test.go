package tests

import (
	"context"
	"sync"
	"time"

	"github.com/board-uai/clocess/db/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// fakeStore is an in-memory stand-in for Postgres that mirrors the SQL in db/queries.
type fakeStore struct {
	mu      sync.Mutex
	nextID  int32
	users   map[int32]*sqlc.User
	remotes map[int32]*sqlc.Remote
	secrets map[int32][]byte // remote id -> encrypted key
	files   map[int32]*sqlc.File
	invites map[string]*fakeInvite
	resets  map[string]*fakeReset // key: string(token hash)
}

type fakeInvite struct {
	expires time.Time // zero = never
	used    bool
}

type fakeReset struct {
	userID  int32
	expires time.Time
	used    bool
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		users:   map[int32]*sqlc.User{},
		remotes: map[int32]*sqlc.Remote{},
		secrets: map[int32][]byte{},
		files:   map[int32]*sqlc.File{},
		invites: map[string]*fakeInvite{},
		resets:  map[string]*fakeReset{},
	}
}

func (s *fakeStore) invite(email string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.invites[email] = &fakeInvite{}
}

func (s *fakeStore) CreateUserWithInvite(_ context.Context, arg sqlc.CreateUserWithInviteParams) (int32, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	inv, ok := s.invites[arg.Email]
	if !ok || inv.used || (!inv.expires.IsZero() && !inv.expires.After(time.Now())) {
		return 0, pgx.ErrNoRows
	}
	for _, u := range s.users {
		if u.Email == arg.Email {
			return 0, errUnique // the real statement rolls back, the invite stays unused
		}
	}
	inv.used = true
	id := s.id()
	s.users[id] = &sqlc.User{ID: id, Email: arg.Email, PasswordHash: arg.PasswordHash, Active: true}
	return id, nil
}

func (s *fakeStore) DeleteInvitesByEmail(_ context.Context, email string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.invites, email)
	return nil
}

func (s *fakeStore) CreatePasswordReset(_ context.Context, arg sqlc.CreatePasswordResetParams) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resets[string(arg.TokenHash)] = &fakeReset{userID: arg.UserID, expires: arg.ExpiresAt.Time}
	return nil
}

func (s *fakeStore) ConsumePasswordReset(_ context.Context, tokenHash []byte) (int32, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.resets[string(tokenHash)]
	if !ok || r.used || !r.expires.After(time.Now()) {
		return 0, pgx.ErrNoRows
	}
	r.used = true
	return r.userID, nil
}

func (s *fakeStore) DeletePasswordResetsForUser(_ context.Context, userID int32) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, r := range s.resets {
		if r.userID == userID {
			delete(s.resets, k)
		}
	}
	return nil
}

// DeleteUser mirrors the ON DELETE CASCADE chain: remotes, their secrets, files, resets.
func (s *fakeStore) DeleteUser(_ context.Context, id int32) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.users[id]; !ok {
		return 0, nil
	}
	delete(s.users, id)
	for rid, r := range s.remotes {
		if r.UserID == id {
			delete(s.remotes, rid)
			delete(s.secrets, rid)
		}
	}
	for fid, f := range s.files {
		if f.UserID == id {
			delete(s.files, fid)
		}
	}
	for k, r := range s.resets {
		if r.userID == id {
			delete(s.resets, k)
		}
	}
	return 1, nil
}

func (s *fakeStore) CountUserFiles(_ context.Context, userID int32) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var n int64
	for _, f := range s.files {
		if f.UserID == userID {
			n++
		}
	}
	return n, nil
}

func (s *fakeStore) id() int32 { s.nextID++; return s.nextID }

var errUnique = &pgconn.PgError{Code: "23505"}
var errFK = &pgconn.PgError{Code: "23503"}

func (s *fakeStore) CreateUser(_ context.Context, arg sqlc.CreateUserParams) (int32, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, u := range s.users {
		if u.Email == arg.Email {
			return 0, errUnique
		}
	}
	id := s.id()
	s.users[id] = &sqlc.User{ID: id, Email: arg.Email, PasswordHash: arg.PasswordHash, Active: true}
	return id, nil
}

func (s *fakeStore) GetUserByEmail(_ context.Context, email string) (sqlc.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, u := range s.users {
		if u.Email == email {
			return *u, nil
		}
	}
	return sqlc.User{}, pgx.ErrNoRows
}

func (s *fakeStore) GetUserEmailById(_ context.Context, id int32) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if u, ok := s.users[id]; ok {
		return u.Email, nil
	}
	return "", pgx.ErrNoRows
}

func (s *fakeStore) GetUserPasswordHash(_ context.Context, id int32) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if u, ok := s.users[id]; ok {
		return u.PasswordHash, nil
	}
	return "", pgx.ErrNoRows
}

func (s *fakeStore) ChangeUserPassword(_ context.Context, arg sqlc.ChangeUserPasswordParams) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if u, ok := s.users[arg.ID]; ok {
		u.PasswordHash = arg.PasswordHash
	}
	return nil
}

func (s *fakeStore) DeactivateUser(_ context.Context, id int32) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if u, ok := s.users[id]; ok {
		u.Active = false
	}
	return nil
}

func (s *fakeStore) GetAllUserFiles(_ context.Context, userID int32) ([]sqlc.GetAllUserFilesRow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []sqlc.GetAllUserFilesRow
	for _, f := range s.files {
		if f.UserID == userID {
			out = append(out, sqlc.GetAllUserFilesRow{ID: f.ID, Filename: f.Filename, FileType: f.FileType})
		}
	}
	return out, nil
}

func (s *fakeStore) GetUserFile(_ context.Context, arg sqlc.GetUserFileParams) (sqlc.GetUserFileRow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if f, ok := s.files[arg.ID]; ok && f.UserID == arg.UserID {
		return sqlc.GetUserFileRow{Filename: f.Filename, RemoteID: f.RemoteID}, nil
	}
	return sqlc.GetUserFileRow{}, pgx.ErrNoRows
}

func (s *fakeStore) GetNextFileID(context.Context) (int32, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.id(), nil
}

func (s *fakeStore) CreateFileRecord(_ context.Context, arg sqlc.CreateFileRecordParams) (int32, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files[arg.ID] = &sqlc.File{ID: arg.ID, UserID: arg.UserID, Filename: arg.Filename, FileType: arg.FileType, DiskPath: arg.DiskPath, RemoteID: arg.RemoteID, SizeBytes: arg.SizeBytes}
	return arg.ID, nil
}

func (s *fakeStore) DeleteFile(_ context.Context, arg sqlc.DeleteFileParams) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.files[arg.ID]
	if !ok || f.UserID != arg.UserID {
		return "", pgx.ErrNoRows
	}
	delete(s.files, arg.ID)
	return f.Filename, nil
}

func (s *fakeStore) CreateRemote(_ context.Context, arg sqlc.CreateRemoteParams) (int32, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.id()
	s.remotes[id] = &sqlc.Remote{ID: id, UserID: arg.UserID, Host: arg.Host, Port: arg.Port, Username: arg.Username,
		BasePath: arg.BasePath, PublicKey: arg.PublicKey, HostKeyFingerprint: arg.HostKeyFingerprint, Active: true, QuotaBytes: arg.QuotaBytes}
	return id, nil
}

func (s *fakeStore) CreateRemoteSecret(_ context.Context, arg sqlc.CreateRemoteSecretParams) (int32, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.secrets[arg.RemoteID.Int32] = arg.EncryptedPrivateKey
	return s.id(), nil
}

func (s *fakeStore) GetUserRemotes(_ context.Context, userID int32) ([]sqlc.GetUserRemotesRow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []sqlc.GetUserRemotesRow
	for _, r := range s.remotes {
		if r.UserID == userID && r.Active {
			out = append(out, sqlc.GetUserRemotesRow{ID: r.ID, Host: r.Host, Port: r.Port, Username: r.Username, BasePath: r.BasePath,
				QuotaBytes: r.QuotaBytes, UsedBytes: s.usedLocked(r.ID)})
		}
	}
	return out, nil
}

func (s *fakeStore) GetRemoteConnection(_ context.Context, arg sqlc.GetRemoteConnectionParams) (sqlc.GetRemoteConnectionRow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.remotes[arg.ID]
	key, hasKey := s.secrets[arg.ID]
	if !ok || r.UserID != arg.UserID || !hasKey || !r.Active {
		return sqlc.GetRemoteConnectionRow{}, pgx.ErrNoRows
	}
	return sqlc.GetRemoteConnectionRow{ID: r.ID, Host: r.Host, Port: r.Port, Username: r.Username, BasePath: r.BasePath,
		HostKeyFingerprint: r.HostKeyFingerprint, QuotaBytes: r.QuotaBytes, EncryptedPrivateKey: key, KeyVersion: 1}, nil
}

func (s *fakeStore) countLocked(remoteID int32) int64 {
	var n int64
	for _, f := range s.files {
		if f.RemoteID == remoteID {
			n++
		}
	}
	return n
}

func (s *fakeStore) usedLocked(remoteID int32) int64 {
	var n int64
	for _, f := range s.files {
		if f.RemoteID == remoteID {
			n += f.SizeBytes
		}
	}
	return n
}

func (s *fakeStore) DeactivateUserRemote(_ context.Context, arg sqlc.DeactivateUserRemoteParams) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.remotes[arg.ID]
	if !ok || r.UserID != arg.UserID || s.countLocked(arg.ID) > 0 {
		return 0, nil
	}
	r.Active = false
	return 1, nil
}

func (s *fakeStore) DeleteUserRemote(_ context.Context, arg sqlc.DeleteUserRemoteParams) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.remotes[arg.ID]
	if !ok || r.UserID != arg.UserID || s.countLocked(arg.ID) > 0 {
		return 0, nil
	}
	delete(s.remotes, arg.ID)
	delete(s.secrets, arg.ID)
	return 1, nil
}

func (s *fakeStore) GetRemoteUsage(_ context.Context, arg sqlc.GetRemoteUsageParams) (sqlc.GetRemoteUsageRow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.remotes[arg.ID]
	if !ok || r.UserID != arg.UserID {
		return sqlc.GetRemoteUsageRow{}, pgx.ErrNoRows
	}
	return sqlc.GetRemoteUsageRow{ID: r.ID, Active: r.Active, QuotaBytes: r.QuotaBytes,
		FileCount: s.countLocked(r.ID), UsedBytes: s.usedLocked(r.ID)}, nil
}

func (s *fakeStore) SetRemoteQuota(_ context.Context, arg sqlc.SetRemoteQuotaParams) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.remotes[arg.ID]
	if !ok || r.UserID != arg.UserID {
		return 0, nil
	}
	r.QuotaBytes = arg.QuotaBytes
	return 1, nil
}
