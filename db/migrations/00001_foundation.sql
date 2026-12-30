-- +goose Up

-- Role grup runtime tanpa login/password. Login aplikasi dibuat operator lalu
-- diberi GRANT marketing_app; lihat README. Role berlaku se-cluster.
-- +goose StatementBegin
DO $$
BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'marketing_app') THEN
    CREATE ROLE marketing_app NOLOGIN;
  END IF;
END
$$;
-- +goose StatementEnd

CREATE TABLE users (
  id uuid PRIMARY KEY,
  username text NOT NULL CHECK (btrim(username) <> '' AND username !~ '@'),
  -- '@' wajib agar identifier login email dan username tidak pernah ambigu.
  email text CHECK (email ~ '@'),
  display_name text NOT NULL CHECK (btrim(display_name) <> ''),
  password_hash text NOT NULL,
  role text NOT NULL CHECK (role IN ('supervisor', 'staff')),
  is_active boolean NOT NULL DEFAULT true,
  must_change_password boolean NOT NULL DEFAULT true,
  version bigint NOT NULL DEFAULT 1,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_username_key ON users (lower(username));
CREATE UNIQUE INDEX users_email_key ON users (lower(email)) WHERE email IS NOT NULL;

CREATE TABLE sessions (
  id uuid PRIMARY KEY,
  user_id uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
  -- 32 byte SHA-256; menolak token plaintext yang tersimpan tanpa sengaja.
  token_hash bytea NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
  csrf_token_hash bytea NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  last_seen_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL,
  idle_expires_at timestamptz NOT NULL,
  revoked_at timestamptz,
  CHECK (idle_expires_at <= expires_at)
);
CREATE INDEX sessions_user_id_idx ON sessions (user_id);
CREATE INDEX sessions_expires_at_idx ON sessions (expires_at);

-- event_id beserta FK/index baru ditambahkan pada M4 (PRD 13.5).
CREATE TABLE audit_logs (
  id uuid PRIMARY KEY,
  actor_id uuid REFERENCES users (id) ON DELETE RESTRICT,
  subject_user_id uuid REFERENCES users (id) ON DELETE RESTRICT,
  entity_type text NOT NULL,
  action text NOT NULL,
  before_data jsonb,
  after_data jsonb,
  reason text,
  request_id text NOT NULL,
  operation_key uuid,
  request_fingerprint bytea,
  result_ref jsonb,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX audit_logs_operation_key ON audit_logs (actor_id, operation_key)
  WHERE operation_key IS NOT NULL;
CREATE INDEX audit_logs_subject_user_id_idx ON audit_logs (subject_user_id);
CREATE INDEX audit_logs_created_at_idx ON audit_logs (created_at, id);

CREATE TABLE workspace_settings (
  id smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),
  default_reminder_time time NOT NULL DEFAULT '09:00',
  version bigint NOT NULL DEFAULT 1,
  updated_by uuid REFERENCES users (id) ON DELETE RESTRICT,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO workspace_settings DEFAULT VALUES;

CREATE TABLE auth_rate_limits (
  bucket_hash bytea PRIMARY KEY,
  window_started_at timestamptz NOT NULL,
  failures integer NOT NULL DEFAULT 0 CHECK (failures >= 0),
  blocked_until timestamptz,
  expires_at timestamptz NOT NULL
);
CREATE INDEX auth_rate_limits_expires_at_idx ON auth_rate_limits (expires_at);

-- Hak minimum: audit append-only, user tidak dapat dihapus, settings singleton.
GRANT USAGE ON SCHEMA public TO marketing_app;
GRANT SELECT, INSERT, UPDATE ON users TO marketing_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON sessions, auth_rate_limits TO marketing_app;
GRANT SELECT, INSERT ON audit_logs TO marketing_app;
GRANT SELECT, UPDATE ON workspace_settings TO marketing_app;
