package tasks

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"unggulmart/marketing-workspace/apps/api/internal/platform/httpx"
)

func person(alias string) string {
	return `jsonb_build_object('id', ` + alias + `.id, 'display_name', ` + alias + `.display_name, 'role', ` + alias + `.role, 'is_active', ` + alias + `.is_active)`
}

// Tenggat tanggal berakhir bersama harinya di WITA; tenggat jam berakhir tepat waktu itu.
const overdue = `(t.status <> 'done' AND t.archived_at IS NULL AND
	COALESCE(t.due_at < now(), t.due_date < (now() AT TIME ZONE 'Asia/Makassar')::date, false))`

// dueDay adalah tanggal tenggat di WITA untuk filter rentang.
const dueDay = `COALESCE(t.due_date, (t.due_at AT TIME ZONE 'Asia/Makassar')::date)`

var (
	summaryColumns = `t.id::text, t.number, t.title, t.status, t.priority, ` + person("c") + `, ` + person("a") + `,
		CASE WHEN r.id IS NOT NULL THEN ` + person("r") + ` END, t.requires_review, t.due_date::text, t.due_at, ` + overdue + `,
		(SELECT jsonb_build_object('done', count(*) FILTER (WHERE is_checked), 'total', count(*)) FROM task_checklist_items WHERE task_id = t.id),
		t.completed_at, CASE WHEN f.id IS NOT NULL THEN ` + person("f") + ` END, t.completion_method, t.archived_at,
		t.version, t.content_revision, t.created_at, t.updated_at`
	fromTasks = ` FROM tasks t JOIN users c ON c.id = t.creator_id JOIN users a ON a.id = t.assignee_id
		LEFT JOIN users r ON r.id = t.reviewer_id LEFT JOIN users f ON f.id = t.completed_by `
)

type querier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func readTask(ctx context.Context, q querier, actor viewer, id string) (Task, error) {
	rows, _ := q.Query(ctx, `SELECT `+summaryColumns+`, t.description,
		(SELECT COALESCE(jsonb_agg(jsonb_build_object('id', id, 'label', label, 'is_checked', is_checked) ORDER BY position), '[]')
			FROM task_checklist_items WHERE task_id = t.id),
		(SELECT COALESCE(jsonb_agg(jsonb_build_object('id', id, 'label', label, 'url', url) ORDER BY created_at, id), '[]')
			FROM task_links WHERE task_id = t.id)`+fromTasks+`WHERE t.id = $1`, id)
	task, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Task])
	if errors.Is(err, pgx.ErrNoRows) {
		return task, httpx.NotFound
	}
	if err != nil {
		return task, err
	}
	finish(&task.Summary, actor)
	return task, nil
}

func finish(t *Summary, actor viewer) {
	t.CreatedAt, t.UpdatedAt = t.CreatedAt.UTC(), t.UpdatedAt.UTC()
	for _, at := range []*time.Time{t.DueAt, t.CompletedAt, t.ArchivedAt} {
		if at != nil {
			*at = at.UTC()
		}
	}
	actor.describe(t)
}

func readChanged(ctx context.Context, tx pgx.Tx, actor viewer, change entry) (Task, error) {
	return readTask(ctx, tx, actor, change.taskID)
}

type filter struct {
	assignee, status, priority, dueFrom, dueTo, search *string
	overdue, archived                                  bool
}

func (s *Service) list(ctx context.Context, actor viewer, f filter, page httpx.Page) ([]Summary, error) {
	if f.search != nil {
		pattern := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(*f.search) + "%"
		f.search = &pattern
	}
	rows, _ := s.pool.Query(ctx, `SELECT `+summaryColumns+fromTasks+`
		WHERE (t.archived_at IS NOT NULL) = $1
			AND ($2::uuid IS NULL OR t.assignee_id = $2)
			AND ($3::text IS NULL OR t.status = $3)
			AND ($4::text IS NULL OR t.priority = $4)
			AND (NOT $5::boolean OR `+overdue+`)
			AND ($6::text IS NULL OR `+dueDay+` >= $6::date)
			AND ($7::text IS NULL OR `+dueDay+` <= $7::date)
			AND ($8::text IS NULL OR t.title ILIKE $8 OR t.description ILIKE $8)
			AND ($9::timestamptz IS NULL OR (t.created_at, t.id) < ($9, $10::uuid))
		ORDER BY t.created_at DESC, t.id DESC LIMIT $11`,
		f.archived, f.assignee, f.status, f.priority, f.overdue, f.dueFrom, f.dueTo, f.search, page.At, page.ID, page.Limit+1)
	tasks, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Summary])
	for i := range tasks {
		finish(&tasks[i], actor)
	}
	return tasks, err
}

var commentColumns = `m.id::text, ` + person("u") + `, m.body, m.created_at
	FROM task_comments m JOIN users u ON u.id = m.author_id `

func scanComment(row pgx.CollectableRow) (Comment, error) {
	comment, err := pgx.RowToStructByPos[Comment](row)
	comment.CreatedAt = comment.CreatedAt.UTC()
	return comment, err
}

func readNewComment(ctx context.Context, tx pgx.Tx, _ viewer, change entry) (Comment, error) {
	rows, _ := tx.Query(ctx, `SELECT `+commentColumns+`WHERE m.id = $1`, change.ref)
	return pgx.CollectExactlyOneRow(rows, scanComment)
}

func (s *Service) comments(ctx context.Context, taskID string, page httpx.Page) ([]Comment, error) {
	rows, _ := s.pool.Query(ctx, `SELECT `+commentColumns+`
		WHERE m.task_id = $1 AND ($2::timestamptz IS NULL OR (m.created_at, m.id) < ($2, $3::uuid))
		ORDER BY m.created_at DESC, m.id DESC LIMIT $4`, taskID, page.At, page.ID, page.Limit+1)
	return pgx.CollectRows(rows, scanComment)
}

type TaskRef struct {
	ID     string `json:"id"`
	Number int64  `json:"number"`
	Title  string `json:"title"`
}

// Activity pada feed tim; rincian perubahan hanya ada pada riwayat task.
type Activity struct {
	ID        string    `json:"id"`
	Task      TaskRef   `json:"task"`
	Actor     Person    `json:"actor"`
	Action    string    `json:"action"`
	CreatedAt time.Time `json:"created_at"`
}

type History struct {
	Activity
	Reason     *string         `json:"reason"`
	BeforeData json.RawMessage `json:"before_data"`
	AfterData  json.RawMessage `json:"after_data"`
}

var activityColumns = `l.id::text, jsonb_build_object('id', t.id, 'number', t.number, 'title', t.title), ` + person("u") + `, l.action, l.created_at`

const fromActivity = ` FROM task_activity_logs l JOIN tasks t ON t.id = l.task_id JOIN users u ON u.id = l.actor_id `

func (s *Service) activities(ctx context.Context, page httpx.Page) ([]Activity, error) {
	rows, _ := s.pool.Query(ctx, `SELECT `+activityColumns+fromActivity+`
		WHERE ($1::timestamptz IS NULL OR (l.created_at, l.id) < ($1, $2::uuid))
		ORDER BY l.created_at DESC, l.id DESC LIMIT $3`, page.At, page.ID, page.Limit+1)
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Activity, error) {
		item, err := pgx.RowToStructByPos[Activity](row)
		item.CreatedAt = item.CreatedAt.UTC()
		return item, err
	})
}

func (s *Service) history(ctx context.Context, taskID string, page httpx.Page) ([]History, error) {
	rows, _ := s.pool.Query(ctx, `SELECT `+activityColumns+`, l.reason, l.before_data, l.after_data`+fromActivity+`
		WHERE l.task_id = $1 AND ($2::timestamptz IS NULL OR (l.created_at, l.id) < ($2, $3::uuid))
		ORDER BY l.created_at DESC, l.id DESC LIMIT $4`, taskID, page.At, page.ID, page.Limit+1)
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (History, error) {
		item, err := pgx.RowToStructByPos[History](row)
		item.CreatedAt = item.CreatedAt.UTC()
		return item, err
	})
}

type Counts struct {
	Todo       int `json:"todo"`
	InProgress int `json:"in_progress"`
	Done       int `json:"done"`
	Overdue    int `json:"overdue"`
}

type Dashboard struct {
	Counts     Counts     `json:"counts"`
	Activities []Activity `json:"activities"`
}

func (s *Service) dashboard(ctx context.Context, assignee *string) (Dashboard, error) {
	rows, _ := s.pool.Query(ctx, `
		SELECT count(*) FILTER (WHERE t.status = 'todo'), count(*) FILTER (WHERE t.status = 'in_progress'),
			count(*) FILTER (WHERE t.status = 'done'), count(*) FILTER (WHERE `+overdue+`)
		FROM tasks t WHERE t.archived_at IS NULL AND ($1::uuid IS NULL OR t.assignee_id = $1)`, assignee)
	counts, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Counts])
	if err != nil {
		return Dashboard{}, err
	}
	recent, err := s.activities(ctx, httpx.Page{Limit: 19}) // LIMIT 20
	if recent == nil {
		recent = []Activity{}
	}
	return Dashboard{counts, recent}, err
}
