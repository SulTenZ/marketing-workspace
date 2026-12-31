package tasks

import (
	"context"
	"errors"
	"uuid"

	"github.com/jackc/pgx/v5"

	"unggulmart/marketing-workspace/apps/api/internal/command"
	"unggulmart/marketing-workspace/apps/api/internal/platform/httpx"
)

var commentColumns = `m.id::text, ` + PersonJSON("u") + `, m.body, m.created_at, m.edited_at, t.archived_at IS NOT NULL
	FROM task_comments m JOIN users u ON u.id = m.author_id JOIN tasks t ON t.id = m.task_id WHERE m.deleted_at IS NULL AND `

func scanComment(actor viewer) pgx.RowToFunc[Comment] {
	return func(row pgx.CollectableRow) (c Comment, err error) {
		var archived bool
		err = row.Scan(&c.ID, &c.Author, &c.Body, &c.CreatedAt, &c.EditedAt, &archived)
		c.CreatedAt = c.CreatedAt.UTC()
		if c.EditedAt != nil {
			*c.EditedAt = c.EditedAt.UTC()
		}
		c.CanEdit = !archived && c.Author.ID == actor.id
		c.CanDelete = !archived && (c.Author.ID == actor.id || actor.supervisor)
		return c, err
	}
}

func readComment(ctx context.Context, tx pgx.Tx, actor viewer, change entry) (Comment, error) {
	rows, _ := tx.Query(ctx, `SELECT `+commentColumns+`m.id = $1`, change.ref)
	comment, err := pgx.CollectExactlyOneRow(rows, scanComment(actor))
	if errors.Is(err, pgx.ErrNoRows) {
		err = httpx.NotFound
	}
	return comment, err
}

func (s *Service) comments(ctx context.Context, actor viewer, taskID string, page httpx.Page) ([]Comment, error) {
	rows, _ := s.pool.Query(ctx, `SELECT `+commentColumns+`
		m.task_id = $1 AND ($2::timestamptz IS NULL OR (m.created_at, m.id) < ($2, $3::uuid))
		ORDER BY m.created_at DESC, m.id DESC LIMIT $4`, taskID, page.At, page.ID, page.Limit+1)
	return pgx.CollectRows(rows, scanComment(actor))
}

// AddComment tidak memakai expected_version dan tidak menaikkan versi task (PRD 16.2).
func (s *Service) AddComment(ctx context.Context, cmd command.Command, id, body string) (Comment, error) {
	fields := map[string]string{}
	command.CheckText(fields, "body", body, 1, command.MaxText)
	if err := httpx.Invalid(fields); err != nil {
		return Comment{}, err
	}
	return run(ctx, s, cmd, readComment, onTask(ctx, id, guard{action: CommentOn}, func(tx pgx.Tx, actor viewer, _ *Task) (entry, error) {
		commentID := uuid.New().String()
		_, err := tx.Exec(ctx, `INSERT INTO task_comments (id, task_id, author_id, body) VALUES ($1, $2, $3, $4)`, commentID, id, actor.id, body)
		return entry{action: "comment.add", ref: commentID}, err
	}))
}

// UpdateComment hanya untuk penulisnya. Riwayat tidak menyimpan isi lama maupun baru.
func (s *Service) UpdateComment(ctx context.Context, cmd command.Command, id, commentID, body string) (Comment, error) {
	fields := map[string]string{}
	command.CheckText(fields, "body", body, 1, command.MaxText)
	if err := httpx.Invalid(fields); err != nil {
		return Comment{}, err
	}
	return run(ctx, s, cmd, readComment, onTask(ctx, id, guard{action: CommentOn}, func(tx pgx.Tx, actor viewer, _ *Task) (entry, error) {
		author, err := commentAuthor(ctx, tx, id, commentID)
		if err != nil {
			return entry{}, err
		}
		if author != actor.id {
			return entry{}, httpx.Forbidden
		}
		_, err = tx.Exec(ctx, `UPDATE task_comments SET body = $2, edited_at = now() WHERE id = $1`, commentID, body)
		return entry{action: "comment.update", ref: commentID}, err
	}))
}

// DeleteComment mengosongkan isi; hanya fakta penghapusan yang tersisa.
func (s *Service) DeleteComment(ctx context.Context, cmd command.Command, id, commentID string) error {
	nothing := func(context.Context, pgx.Tx, viewer, entry) (struct{}, error) { return struct{}{}, nil }
	_, err := run(ctx, s, cmd, nothing, onTask(ctx, id, guard{action: CommentOn}, func(tx pgx.Tx, actor viewer, _ *Task) (entry, error) {
		author, err := commentAuthor(ctx, tx, id, commentID)
		if err != nil {
			return entry{}, err
		}
		if author != actor.id && !actor.supervisor {
			return entry{}, httpx.Forbidden
		}
		_, err = tx.Exec(ctx, `UPDATE task_comments SET body = '', deleted_at = now(), deleted_by = $2 WHERE id = $1`, commentID, actor.id)
		return entry{action: "comment.delete", ref: commentID}, err
	}))
	return err
}

func commentAuthor(ctx context.Context, tx pgx.Tx, taskID, commentID string) (author string, err error) {
	err = tx.QueryRow(ctx, `SELECT author_id::text FROM task_comments WHERE id = $1 AND task_id = $2 AND deleted_at IS NULL`,
		commentID, taskID).Scan(&author)
	if errors.Is(err, pgx.ErrNoRows) {
		err = httpx.NotFound
	}
	return author, err
}
