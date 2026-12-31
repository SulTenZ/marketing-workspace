-- +goose Up

-- Penulis dapat mengubah atau menghapus komentar. Isi komentar terhapus dikosongkan.
ALTER TABLE task_comments
  ADD COLUMN edited_at timestamptz,
  ADD COLUMN deleted_at timestamptz,
  ADD COLUMN deleted_by uuid REFERENCES users (id) ON DELETE RESTRICT,
  DROP CONSTRAINT task_comments_body_check,
  ADD CONSTRAINT task_comments_body CHECK (
    char_length(body) <= 5000 AND (btrim(body) <> '') = (deleted_at IS NULL)),
  ADD CONSTRAINT task_comments_deleted CHECK ((deleted_at IS NULL) = (deleted_by IS NULL));
GRANT UPDATE (body, edited_at, deleted_at, deleted_by) ON task_comments TO marketing_app;
