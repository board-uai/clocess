-- +goose Up
-- signups are invite-only: an email can register (password or Google) only with an unused invite
CREATE TABLE invites (
  id SERIAL PRIMARY KEY,
  email text NOT NULL UNIQUE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  expires_at TIMESTAMPTZ,
  used_at TIMESTAMPTZ
);

-- forgot-password tokens: only the sha256 of the token is stored, each is single use
CREATE TABLE password_resets (
  id SERIAL PRIMARY KEY,
  user_id integer NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  token_hash bytea NOT NULL UNIQUE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  expires_at TIMESTAMPTZ NOT NULL,
  used_at TIMESTAMPTZ
);

CREATE INDEX idx_password_resets_user_id ON password_resets(user_id);

-- +goose Down
DROP TABLE password_resets;
DROP TABLE invites;
