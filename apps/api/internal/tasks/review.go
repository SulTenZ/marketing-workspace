package tasks

import (
	"context"
	"errors"
	"uuid"

	"github.com/jackc/pgx/v5"

	"unggulmart/marketing-workspace/apps/api/internal/command"
	"unggulmart/marketing-workspace/apps/api/internal/notifications"
	"unggulmart/marketing-workspace/apps/api/internal/platform/httpx"
)

// published adalah tipe yang dilihat publik; milik Staff harus disetujui Supervisor.
func published(kind string) bool { return kind == "content" || kind == "flyer" }

func requiresReview(kind, assigneeRole string) bool {
	return published(kind) && assigneeRole == "staff"
}

// RequestReview membuka putaran review baru dan mengunci isi tugas.
func (s *Service) RequestReview(ctx context.Context, cmd command.Command, id, reviewerID string, version int64) (Task, error) {
	fields := map[string]string{}
	if !command.ValidUUID(reviewerID) {
		fields["reviewer_id"] = "Pilih reviewer yang aktif."
	}
	return s.change(ctx, cmd, id, guard{action: RequestReview, version: version}, fields,
		func(tx pgx.Tx, actor viewer, t *Task) (entry, error) {
			if err := lockReviewer(ctx, tx, t, reviewerID); err != nil {
				return entry{}, err
			}
			if open := openItems(t); len(open) > 0 {
				return entry{}, &httpx.Problem{Code: httpx.ChecklistIncomplete, Fields: open}
			}
			if t.Kind != "other" && len(activeFiles(t)) == 0 {
				return entry{}, httpx.FileRequired
			}
			var round int
			if err := tx.QueryRow(ctx, `
				UPDATE tasks SET status = 'review', reviewer_id = $2, review_sequence = review_sequence + 1
				WHERE id = $1 RETURNING review_sequence`, id, reviewerID).Scan(&round); err != nil {
				return entry{}, err
			}
			reviewID := uuid.New().String()
			if _, err := tx.Exec(ctx, `
				INSERT INTO task_reviews (id, task_id, round, requested_by, reviewer_id, content_revision)
				VALUES ($1, $2, $3, $4, $5, $6)`, reviewID, id, round, actor.id, reviewerID, t.ContentRevision); err != nil {
				return entry{}, err
			}
			return entry{
				action: "review.request",
				before: map[string]any{"status": t.Status},
				after:  map[string]any{"status": "review", "round": round, "reviewer_id": reviewerID},
			}, notifications.Review(ctx, tx, "review_requested", actor.id, reviewerID, id, reviewID)
		})
}

// lockReviewer menahan deaktivasi dan perubahan role reviewer sampai permintaan commit.
func lockReviewer(ctx context.Context, tx pgx.Tx, t *Task, id string) error {
	var active bool
	var role string
	err := tx.QueryRow(ctx, `SELECT is_active, role FROM users WHERE id = $1 FOR SHARE`, id).Scan(&active, &role)
	message := ""
	switch {
	case err != nil && !errors.Is(err, pgx.ErrNoRows):
		return err
	case err != nil || !active:
		message = "Pilih reviewer yang aktif."
	case id == t.Assignee.ID:
		message = "Reviewer harus orang lain, bukan penanggung jawab."
	case t.RequiresReview && role != "supervisor":
		message = "Konten dan flyer dari Staff harus direview Supervisor."
	default:
		return nil
	}
	return httpx.Invalid(map[string]string{"reviewer_id": message})
}

// Decide menutup putaran yang sedang berjalan dengan Approve, RequestChanges, atau CancelReview.
func (s *Service) Decide(ctx context.Context, cmd command.Command, id, reviewID string, action Action, version int64, note string) (Task, error) {
	fields := map[string]string{}
	switch action {
	case RequestChanges:
		command.CheckText(fields, "note", note, 1, command.MaxText)
	case CancelReview:
		command.CheckText(fields, "reason", note, 1, command.MaxText)
	}
	return s.change(ctx, cmd, id, guard{action: action, version: version, reason: note, override: note}, fields,
		func(tx pgx.Tx, actor viewer, t *Task) (entry, error) {
			change := entry{before: map[string]any{"status": t.Status}, after: map[string]any{"status": "in_progress"}}
			status, event := "cancelled", ""
			change.action = "review.cancel"
			switch action {
			case Approve:
				status, event, change.action = "approved", "task_approved", "review.approve"
				change.after = map[string]any{"status": "done", "completed_by": actor.id, "completion_method": "review-approved"}
			case RequestChanges:
				status, event, change.action = "changes_requested", "changes_requested", "review.request_changes"
			}
			i := -1
			for n, review := range t.Reviews {
				if review.ID == reviewID {
					i = n
				}
			}
			if i < 0 {
				return entry{}, httpx.NotFound
			}
			change.after["round"] = t.Reviews[i].Round
			// Keputusan hanya berlaku untuk putaran terbuka dan isi yang diajukan.
			tag, err := tx.Exec(ctx, `
				UPDATE task_reviews SET status = $2, note = NULLIF($3, ''), decided_at = now(), decided_by = $4
				WHERE id = $1 AND status = 'pending' AND content_revision = $5`, reviewID, status, note, actor.id, t.ContentRevision)
			if err != nil {
				return entry{}, err
			}
			if tag.RowsAffected() == 0 {
				return entry{}, httpx.VersionConflict
			}
			if action == Approve {
				_, err = tx.Exec(ctx, `
					UPDATE tasks SET status = 'done', completed_at = now(), completed_by = $2, completion_method = 'review-approved'
					WHERE id = $1`, id, actor.id)
			} else {
				_, err = tx.Exec(ctx, `UPDATE tasks SET status = 'in_progress' WHERE id = $1`, id)
			}
			if err != nil || event == "" {
				return change, err
			}
			return change, notifications.Review(ctx, tx, event, actor.id, t.Assignee.ID, id, reviewID)
		})
}
