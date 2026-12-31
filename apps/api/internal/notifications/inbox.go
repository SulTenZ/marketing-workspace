// Package notifications menulis inbox di dalam transaksi domain pemicunya.
package notifications

import (
	"context"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"
)

// TaskAssigned memberi tahu PIC baru. Assignment ke diri sendiri tidak menghasilkan inbox.
func TaskAssigned(ctx context.Context, tx pgx.Tx, actorID, assigneeID, taskID, operationKey string) error {
	if actorID == assigneeID {
		return nil
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO notifications (id, user_id, type, actor_id, task_id, dedupe_key, title, body)
		SELECT $1, $2, 'task_assigned', $3, id, $4, 'Tugas baru untuk Anda', 'TASK-' || number || ' · ' || title
		FROM tasks WHERE id = $5`,
		uuid.New().String(), assigneeID, actorID,
		fmt.Sprintf("task_assigned:%s:%s:%s", taskID, operationKey, assigneeID), taskID)
	return err
}

var reviewTitles = map[string]string{
	"review_requested":  "Tugas menunggu review Anda",
	"changes_requested": "Tugas Anda perlu direvisi",
	"task_approved":     "Tugas Anda disetujui",
}

// Review memberi tahu reviewer atau PIC tentang satu putaran review.
func Review(ctx context.Context, tx pgx.Tx, event, actorID, recipientID, taskID, reviewID string) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO notifications (id, user_id, type, actor_id, task_id, review_id, dedupe_key, title, body)
		SELECT $1, $2, $3, $4, id, $5, $6, $7, 'TASK-' || number || ' · ' || title
		FROM tasks WHERE id = $8`,
		uuid.New().String(), recipientID, event, actorID, reviewID,
		fmt.Sprintf("%s:%s:%s", event, reviewID, recipientID), reviewTitles[event], taskID)
	return err
}
