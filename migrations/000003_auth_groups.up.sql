ALTER TABLE users
  ADD COLUMN email TEXT,
  ADD COLUMN name TEXT NOT NULL DEFAULT '',
  ADD COLUMN password_hash TEXT,
  ADD COLUMN updated_at TIMESTAMPTZ NOT NULL DEFAULT now();

ALTER TABLE users DROP CONSTRAINT users_username_key;
CREATE UNIQUE INDEX users_username_ci_idx ON users (lower(username));
CREATE UNIQUE INDEX users_email_ci_idx ON users (lower(email)) WHERE email IS NOT NULL;

ALTER TABLE namespaces DROP CONSTRAINT namespaces_path_key;
ALTER TABLE namespaces DROP CONSTRAINT namespaces_kind_check;
ALTER TABLE namespaces ALTER COLUMN owner_id DROP NOT NULL;
ALTER TABLE namespaces
  ADD COLUMN parent_id BIGINT REFERENCES namespaces(id) ON DELETE RESTRICT,
  ADD COLUMN full_path TEXT,
  ADD COLUMN depth INTEGER,
  ADD COLUMN visibility TEXT NOT NULL DEFAULT 'public',
  ADD COLUMN updated_at TIMESTAMPTZ NOT NULL DEFAULT now();

UPDATE namespaces SET full_path = path, depth = 0, visibility = 'public';

ALTER TABLE namespaces
  ALTER COLUMN full_path SET NOT NULL,
  ALTER COLUMN depth SET NOT NULL,
  ADD CONSTRAINT namespaces_kind_check CHECK (kind IN ('personal', 'group')),
  ADD CONSTRAINT namespaces_visibility_check CHECK (visibility IN ('private', 'internal', 'public')),
  ADD CONSTRAINT namespaces_depth_check CHECK (depth BETWEEN 0 AND 20),
  ADD CONSTRAINT namespaces_personal_root_check CHECK (
    kind <> 'personal' OR (parent_id IS NULL AND owner_id IS NOT NULL AND depth = 0 AND full_path = path)
  ),
  ADD CONSTRAINT namespaces_group_owner_check CHECK (kind <> 'group' OR owner_id IS NULL),
  ADD CONSTRAINT namespaces_no_self_parent_check CHECK (parent_id IS NULL OR parent_id <> id),
  ADD CONSTRAINT namespaces_group_depth_check CHECK (
    kind <> 'group' OR ((parent_id IS NULL AND depth = 0 AND full_path = path) OR parent_id IS NOT NULL)
  );

CREATE UNIQUE INDEX namespaces_full_path_ci_idx ON namespaces (lower(full_path));
CREATE UNIQUE INDEX namespaces_sibling_path_ci_idx ON namespaces (COALESCE(parent_id, 0), lower(path));
CREATE INDEX namespaces_parent_idx ON namespaces(parent_id);

ALTER TABLE projects DROP CONSTRAINT projects_namespace_id_path_key;
CREATE UNIQUE INDEX projects_namespace_path_ci_idx ON projects (namespace_id, lower(path));

CREATE TABLE group_members (
  namespace_id BIGINT NOT NULL REFERENCES namespaces(id) ON DELETE CASCADE,
  user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  access_level INTEGER NOT NULL CHECK (access_level IN (10, 20, 30, 40, 50)),
  created_by BIGINT REFERENCES users(id),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (namespace_id, user_id)
);

CREATE INDEX group_members_user_idx ON group_members(user_id, namespace_id);
CREATE INDEX project_members_user_idx ON project_members(user_id, project_id);

CREATE TABLE browser_sessions (
  id BIGSERIAL PRIMARY KEY,
  user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  token_digest BYTEA NOT NULL UNIQUE CHECK (octet_length(token_digest) = 32),
  csrf_digest BYTEA NOT NULL CHECK (octet_length(csrf_digest) = 32),
  expires_at TIMESTAMPTZ NOT NULL,
  revoked_at TIMESTAMPTZ,
  last_used_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX browser_sessions_user_idx ON browser_sessions(user_id);
CREATE INDEX browser_sessions_cleanup_idx ON browser_sessions(expires_at) WHERE revoked_at IS NULL;

CREATE TABLE reserved_paths (
  path TEXT PRIMARY KEY
);

INSERT INTO reserved_paths(path) VALUES
  ('-'), ('.well-known'), ('404.html'), ('422.html'), ('500.html'), ('502.html'), ('503.html'),
  ('admin'), ('api'), ('apple-touch-icon.png'), ('assets'), ('auth'), ('brand'), ('dashboard'),
  ('deploy.html'), ('design-preview'), ('explore'), ('favicon.ico'), ('favicon.png'), ('groups'),
  ('health'), ('health_check'), ('help'), ('import'), ('jwt'), ('login'), ('manifest.webmanifest'),
  ('o'), ('oauth'), ('profile'), ('projects'), ('public'), ('robots.txt'), ('s'), ('search'),
  ('sitemap'), ('sitemap.xml'), ('sitemap.xml.gz'), ('snippets'), ('unsubscribes'), ('uploads'),
  ('users'), ('v2');

CREATE FUNCTION enforce_namespace_parent() RETURNS trigger AS $$
DECLARE
  parent_record namespaces%ROWTYPE;
BEGIN
  IF NEW.kind = 'group' AND NEW.parent_id IS NOT NULL THEN
    SELECT * INTO parent_record FROM namespaces WHERE id = NEW.parent_id;
    IF parent_record.kind <> 'group' THEN
      RAISE EXCEPTION 'group parent must be a group namespace';
    END IF;
    IF TG_OP = 'INSERT' OR NEW.parent_id IS DISTINCT FROM OLD.parent_id THEN
      IF NEW.depth <> parent_record.depth + 1 OR NEW.full_path <> parent_record.full_path || '/' || NEW.path THEN
        RAISE EXCEPTION 'inconsistent group depth or full_path';
      END IF;
      IF EXISTS (
        WITH RECURSIVE descendants AS (
          SELECT id, parent_id FROM namespaces WHERE id = NEW.id
          UNION ALL
          SELECT n.id, n.parent_id FROM namespaces n JOIN descendants d ON n.parent_id = d.id
        )
        SELECT 1 FROM descendants WHERE id = NEW.parent_id
      ) THEN
        RAISE EXCEPTION 'namespace cycle detected';
      END IF;
    END IF;
  END IF;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER namespaces_parent_integrity
  BEFORE INSERT OR UPDATE OF parent_id ON namespaces
  FOR EACH ROW EXECUTE FUNCTION enforce_namespace_parent();
