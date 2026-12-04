-- name: CreateRemoteSecret :one
INSERT into remote_secrets(remote_id, encrypted_private_key, key_version)
  values ($1, $2, $3)
  returning id;


-- name: GetRemoteSecret :many
SELECT remote_id, encrypted_private_key, key_version FROM remote_secrets where remote_id = $1;

-- name: CreateRemote :one
INSERT into remotes(user_id, host, port, username, base_path, public_key, host_key_fingerprint, quota_bytes)
  values ($1, $2, $3, $4, $5, $6, $7, $8)
  returning id;

-- name: GetUserRemotes :many
SELECT
    remotes.id, remotes.host, remotes.port, remotes.username, remotes.base_path, remotes.quota_bytes,
    (SELECT coalesce(sum(files.size_bytes), 0) FROM files WHERE files.remote_id = remotes.id)::bigint AS used_bytes
FROM remotes
WHERE remotes.user_id = $1 AND remotes.active = true
ORDER BY remotes.id;

-- name: GetAllUserRemotes :many
SELECT id, host, port, username, base_path FROM remotes WHERE user_id = $1;

-- name: GetRemoteConnection :one
-- only active remotes: a deactivated remote keeps its key but must not be used
SELECT
    remotes.id,
    remotes.host,
    remotes.port,
    remotes.username,
    remotes.base_path,
    remotes.host_key_fingerprint,
    remotes.quota_bytes,
    remote_secrets.encrypted_private_key,
    remote_secrets.key_version
FROM remotes
INNER JOIN remote_secrets
    ON remote_secrets.remote_id = remotes.id
WHERE remotes.id = $1 AND remotes.user_id = $2 AND remotes.active = true;

-- name: GetRemoteUsage :one
SELECT
    remotes.id,
    remotes.active,
    remotes.quota_bytes,
    (SELECT count(*) FROM files WHERE files.remote_id = remotes.id)::bigint AS file_count,
    (SELECT coalesce(sum(files.size_bytes), 0) FROM files WHERE files.remote_id = remotes.id)::bigint AS used_bytes
FROM remotes
WHERE remotes.id = $1 AND remotes.user_id = $2;

-- name: DeactivateUserRemote :execrows
-- keeps the stored key; refused (0 rows) while the remote holds files
UPDATE remotes
SET active = false
WHERE remotes.id = $1 AND remotes.user_id = $2
  AND NOT EXISTS (SELECT 1 FROM files WHERE files.remote_id = remotes.id);

-- name: DeleteUserRemote :execrows
-- remote_secrets cascade; refused (0 rows) while the remote holds files
DELETE FROM remotes
WHERE remotes.id = $1 AND remotes.user_id = $2
  AND NOT EXISTS (SELECT 1 FROM files WHERE files.remote_id = remotes.id);

-- name: SetRemoteQuota :execrows
UPDATE remotes SET quota_bytes = $3 WHERE id = $1 AND user_id = $2;
