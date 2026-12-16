CREATE TABLE pre_auth_sessions (
  id BIGSERIAL PRIMARY KEY,
  token_digest BYTEA NOT NULL UNIQUE CHECK (octet_length(token_digest) = 32),
  csrf_digest BYTEA NOT NULL CHECK (octet_length(csrf_digest) = 32),
  expires_at TIMESTAMPTZ NOT NULL,
  revoked_at TIMESTAMPTZ,
  last_used_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX pre_auth_sessions_cleanup_idx ON pre_auth_sessions(expires_at) WHERE revoked_at IS NULL;
