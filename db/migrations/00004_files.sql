-- +goose Up

-- Hasil kerja berupa file di Google Drive; database hanya menyimpan catatannya.
CREATE TABLE task_files (
  id uuid PRIMARY KEY,
  task_id uuid NOT NULL REFERENCES tasks (id) ON DELETE RESTRICT,
  uploaded_by uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
  name text NOT NULL CHECK (btrim(name) <> '' AND char_length(name) <= 255),
  media_type text NOT NULL,
  size bigint NOT NULL CHECK (size > 0),
  drive_id text NOT NULL UNIQUE,
  status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'ready')),
  created_at timestamptz NOT NULL DEFAULT now(),
  ready_at timestamptz,
  -- Dihapus pengguna, diganti, atau unggahan batal: tidak tampil lagi.
  removed_at timestamptz,
  -- Video dihapus otomatis: tetap tampil sebagai riwayat.
  expired_at timestamptz,
  -- Sudah hilang dari Drive.
  purged_at timestamptz,
  CONSTRAINT task_files_ready CHECK ((status = 'ready') = (ready_at IS NOT NULL)),
  CONSTRAINT task_files_expired CHECK (expired_at IS NULL OR status = 'ready'),
  CONSTRAINT task_files_purged CHECK (purged_at IS NULL OR removed_at IS NOT NULL OR expired_at IS NOT NULL)
);
CREATE INDEX task_files_task_id_idx ON task_files (task_id, created_at, id);

DROP TABLE task_links;

GRANT SELECT, INSERT, UPDATE (status, ready_at, removed_at, expired_at, purged_at) ON task_files TO marketing_app;
