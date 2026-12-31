-- +goose Up

-- Pengingat (event_reminders dan reminder_id) menyusul pada M5 (PRD 13.5).
CREATE TABLE calendar_events (
  id uuid PRIMARY KEY,
  title text NOT NULL CHECK (btrim(title) <> '' AND char_length(title) <= 160),
  description text NOT NULL DEFAULT '' CHECK (char_length(description) <= 20000),
  category text NOT NULL CHECK (category IN ('event', 'promo', 'content', 'meeting', 'general')),
  scale text NOT NULL CHECK (scale IN ('large', 'small')),
  creator_id uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
  pic_id uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
  location text NOT NULL DEFAULT '' CHECK (char_length(location) <= 500),
  is_all_day boolean NOT NULL,
  -- Tanggal WITA; end_date eksklusif.
  start_date date,
  end_date date,
  starts_at timestamptz,
  ends_at timestamptz,
  reminder_revision bigint NOT NULL DEFAULT 1,
  archived_at timestamptz,
  archived_by uuid REFERENCES users (id) ON DELETE RESTRICT,
  version bigint NOT NULL DEFAULT 1,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT calendar_events_schedule CHECK (
    CASE WHEN is_all_day
      THEN num_nonnulls(start_date, end_date) = 2 AND num_nonnulls(starts_at, ends_at) = 0 AND end_date > start_date
      ELSE num_nonnulls(starts_at, ends_at) = 2 AND num_nonnulls(start_date, end_date) = 0 AND ends_at > starts_at END),
  CONSTRAINT calendar_events_archive CHECK ((archived_at IS NULL) = (archived_by IS NULL))
);
CREATE INDEX calendar_events_timed_idx ON calendar_events (starts_at, ends_at) WHERE archived_at IS NULL;
CREATE INDEX calendar_events_all_day_idx ON calendar_events (start_date, end_date) WHERE archived_at IS NULL;
CREATE INDEX calendar_events_pic_id_idx ON calendar_events (pic_id);

ALTER TABLE tasks ADD COLUMN event_id uuid REFERENCES calendar_events (id) ON DELETE RESTRICT;
CREATE INDEX tasks_event_id_idx ON tasks (event_id);

ALTER TABLE audit_logs ADD COLUMN event_id uuid REFERENCES calendar_events (id) ON DELETE RESTRICT;
CREATE INDEX audit_logs_event_id_idx ON audit_logs (event_id, created_at, id);

ALTER TABLE notifications
  ADD COLUMN event_id uuid REFERENCES calendar_events (id) ON DELETE RESTRICT,
  ALTER COLUMN task_id DROP NOT NULL,
  ADD CONSTRAINT notifications_source CHECK (num_nonnulls(task_id, event_id) = 1);
CREATE INDEX notifications_event_id_idx ON notifications (event_id);

-- Tanpa DELETE: event diarsipkan, bukan dihapus.
GRANT SELECT, INSERT, UPDATE ON calendar_events TO marketing_app;
