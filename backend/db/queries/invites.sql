-- name: CreateInvite :one
-- inviting an email again renews the invite (e.g. after the account was deleted)
INSERT INTO invites (email, expires_at)
  VALUES ($1, $2)
  ON CONFLICT (email) DO UPDATE SET expires_at = EXCLUDED.expires_at, used_at = NULL, created_at = now()
  RETURNING id;

-- name: CreateUserWithInvite :one
-- one statement: if the insert fails (email taken) the invite stays unused;
-- no row comes back when there is no valid invite
WITH invite AS (
  UPDATE invites
  SET used_at = now()
  WHERE invites.email = sqlc.arg(email)::text
    AND invites.used_at IS NULL
    AND (invites.expires_at IS NULL OR invites.expires_at > now())
  RETURNING invites.email
)
INSERT INTO users (email, password_hash)
SELECT invite.email, sqlc.arg(password_hash)::text FROM invite
RETURNING id;

-- name: DeleteInvitesByEmail :exec
DELETE FROM invites WHERE email = $1;

-- name: CreatePasswordReset :exec
INSERT INTO password_resets (user_id, token_hash, expires_at)
  VALUES ($1, $2, $3);

-- name: ConsumePasswordReset :one
-- atomic single use: a second request with the same token finds used_at set
UPDATE password_resets
SET used_at = now()
WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now()
RETURNING user_id;

-- name: DeletePasswordResetsForUser :exec
DELETE FROM password_resets WHERE user_id = $1;
