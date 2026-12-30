-- +goose Up

-- Kolom event_id (M4) dan tabel putaran review (M3) sengaja belum ada (PRD 13.5).
-- reviewer_id, requires_review, dan status review sudah dikenal schema, tetapi API M2
-- belum dapat mengisinya.
CREATE TABLE tasks (
  id uuid PRIMARY KEY,
  number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
  title text NOT NULL CHECK (btrim(title) <> '' AND char_length(title) <= 160),
  description text NOT NULL DEFAULT '' CHECK (char_length(description) <= 20000),
  creator_id uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
  assignee_id uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
  reviewer_id uuid REFERENCES users (id) ON DELETE RESTRICT CHECK (reviewer_id <> assignee_id),
  status text NOT NULL DEFAULT 'todo' CHECK (status IN ('todo', 'in_progress', 'review', 'done')),
  priority text NOT NULL DEFAULT 'medium' CHECK (priority IN ('low', 'medium', 'high')),
  requires_review boolean NOT NULL DEFAULT false CHECK (NOT requires_review OR reviewer_id IS NOT NULL),
  due_date date,
  due_at timestamptz,
  content_revision bigint NOT NULL DEFAULT 1,
  review_sequence integer NOT NULL DEFAULT 0,
  completed_at timestamptz,
  completed_by uuid REFERENCES users (id) ON DELETE RESTRICT,
  completion_method text CHECK (completion_method IN ('direct', 'review-approved')),
  archived_at timestamptz,
  archived_by uuid REFERENCES users (id) ON DELETE RESTRICT,
  version bigint NOT NULL DEFAULT 1,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT tasks_single_deadline CHECK (due_date IS NULL OR due_at IS NULL),
  CONSTRAINT tasks_archive CHECK ((archived_at IS NULL) = (archived_by IS NULL)),
  CONSTRAINT tasks_completion CHECK (
    CASE WHEN status = 'done'
      THEN num_nonnulls(completed_at, completed_by, completion_method) = 3
      ELSE num_nonnulls(completed_at, completed_by, completion_method) = 0 END),
  CONSTRAINT tasks_required_review CHECK (
    NOT (requires_review AND status = 'done') OR completion_method = 'review-approved')
);
CREATE INDEX tasks_created_at_idx ON tasks (created_at DESC, id DESC);
CREATE INDEX tasks_assignee_id_idx ON tasks (assignee_id, status, created_at DESC) WHERE archived_at IS NULL;
CREATE INDEX tasks_due_at_idx ON tasks (status, due_at) WHERE archived_at IS NULL AND due_at IS NOT NULL;
CREATE INDEX tasks_due_date_idx ON tasks (status, due_date) WHERE archived_at IS NULL AND due_date IS NOT NULL;

CREATE TABLE task_checklist_items (
  id uuid PRIMARY KEY,
  task_id uuid NOT NULL REFERENCES tasks (id) ON DELETE RESTRICT,
  label text NOT NULL CHECK (btrim(label) <> '' AND char_length(label) <= 500),
  position integer NOT NULL,
  is_checked boolean NOT NULL DEFAULT false,
  checked_by uuid REFERENCES users (id) ON DELETE RESTRICT,
  checked_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  -- Ditunda sampai commit agar reorder dapat menukar posisi dalam satu statement.
  UNIQUE (task_id, position) DEFERRABLE INITIALLY DEFERRED,
  CHECK (num_nonnulls(checked_by, checked_at) = CASE WHEN is_checked THEN 2 ELSE 0 END)
);

-- review_id untuk komentar revisi ditambahkan pada M3.
CREATE TABLE task_comments (
  id uuid PRIMARY KEY,
  task_id uuid NOT NULL REFERENCES tasks (id) ON DELETE RESTRICT,
  author_id uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
  body text NOT NULL CHECK (btrim(body) <> '' AND char_length(body) <= 5000),
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX task_comments_task_id_idx ON task_comments (task_id, created_at DESC, id DESC);

CREATE TABLE task_links (
  id uuid PRIMARY KEY,
  task_id uuid NOT NULL REFERENCES tasks (id) ON DELETE RESTRICT,
  label text NOT NULL CHECK (btrim(label) <> '' AND char_length(label) <= 160),
  url text NOT NULL CHECK (url ~ '^https?://' AND char_length(url) <= 2048),
  added_by uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (task_id, url)
);

CREATE TABLE task_activity_logs (
  id uuid PRIMARY KEY,
  task_id uuid NOT NULL REFERENCES tasks (id) ON DELETE RESTRICT,
  actor_id uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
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
CREATE UNIQUE INDEX task_activity_logs_operation_key ON task_activity_logs (actor_id, operation_key)
  WHERE operation_key IS NOT NULL;
CREATE INDEX task_activity_logs_task_id_idx ON task_activity_logs (task_id, created_at DESC, id DESC);
CREATE INDEX task_activity_logs_created_at_idx ON task_activity_logs (created_at DESC, id DESC);

-- Inbox awal hanya untuk task. Tipe dan referensi lain ditambahkan pada M3-M5.
CREATE TABLE notifications (
  id uuid PRIMARY KEY,
  user_id uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
  type text NOT NULL CHECK (type IN ('task_assigned')),
  actor_id uuid REFERENCES users (id) ON DELETE RESTRICT,
  task_id uuid NOT NULL REFERENCES tasks (id) ON DELETE RESTRICT,
  dedupe_key text NOT NULL UNIQUE,
  title text NOT NULL,
  body text NOT NULL,
  read_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX notifications_user_id_idx ON notifications (user_id, created_at DESC, id DESC);
CREATE INDEX notifications_unread_idx ON notifications (user_id) WHERE read_at IS NULL;

-- Tanpa DELETE untuk task; komentar dan activity append-only.
GRANT SELECT, INSERT, UPDATE ON tasks TO marketing_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON task_checklist_items TO marketing_app;
GRANT SELECT, INSERT, DELETE ON task_links TO marketing_app;
GRANT SELECT, INSERT ON task_comments, task_activity_logs, notifications TO marketing_app;
