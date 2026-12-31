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

-- Wajib review dihitung API dari tipe tugas dan role PIC, bukan sakelar per tugas.
-- CHECK yang memakai requires_review ikut terhapus bersama kolomnya.
ALTER TABLE tasks
  ADD COLUMN kind text NOT NULL DEFAULT 'other' CHECK (kind IN ('content', 'flyer', 'document', 'other')),
  DROP COLUMN requires_review;
CREATE INDEX tasks_reviewer_id_idx ON tasks (reviewer_id) WHERE status = 'review';

CREATE TABLE task_reviews (
  id uuid PRIMARY KEY,
  task_id uuid NOT NULL REFERENCES tasks (id) ON DELETE RESTRICT,
  round integer NOT NULL CHECK (round > 0),
  status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'changes_requested', 'cancelled')),
  requested_by uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
  reviewer_id uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT CHECK (reviewer_id <> requested_by),
  content_revision bigint NOT NULL,
  -- Catatan revisi atau alasan pembatalan.
  note text CHECK (btrim(note) <> '' AND char_length(note) <= 5000),
  requested_at timestamptz NOT NULL DEFAULT now(),
  decided_at timestamptz,
  decided_by uuid REFERENCES users (id) ON DELETE RESTRICT,
  UNIQUE (task_id, round),
  CONSTRAINT task_reviews_decision CHECK (
    num_nonnulls(decided_at, decided_by) = CASE WHEN status = 'pending' THEN 0 ELSE 2 END),
  CONSTRAINT task_reviews_note CHECK ((note IS NOT NULL) = (status IN ('changes_requested', 'cancelled')))
);
CREATE UNIQUE INDEX task_reviews_pending ON task_reviews (task_id) WHERE status = 'pending';

-- +goose StatementBegin
CREATE FUNCTION reject_final_review() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'DELETE' OR OLD.status <> 'pending' THEN
    RAISE EXCEPTION 'Putaran review sudah final.' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER task_reviews_final BEFORE UPDATE OR DELETE ON task_reviews
  FOR EACH ROW EXECUTE FUNCTION reject_final_review();

ALTER TABLE notifications
  ADD COLUMN review_id uuid REFERENCES task_reviews (id) ON DELETE RESTRICT,
  DROP CONSTRAINT notifications_type_check,
  ADD CONSTRAINT notifications_type CHECK (
    type IN ('task_assigned', 'review_requested', 'changes_requested', 'task_approved')),
  ADD CONSTRAINT notifications_review CHECK ((type = 'task_assigned') = (review_id IS NULL));

GRANT SELECT, INSERT, UPDATE (status, note, decided_at, decided_by) ON task_reviews TO marketing_app;
