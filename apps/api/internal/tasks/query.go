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

// PersonJSON membentuk Person dari alias tabel users.
func PersonJSON(alias string) string {
	return `jsonb_build_object('id', ` + alias + `.id, 'display_name', ` + alias + `.display_name, 'role', ` + alias + `.role, 'is_active', ` + alias + `.is_active)`
}

// Overdue memakai alias t. Tenggat tanggal berakhir bersama harinya di WITA; tenggat jam berakhir tepat waktu itu.
const Overdue = `(t.status <> 'done' AND t.archived_at IS NULL AND
	COALESCE(t.due_at < now(), t.due_date < (now() AT TIME ZONE 'Asia/Makassar')::date, false))`

// dueDay adalah tanggal tenggat di WITA untuk filter rentang.
const dueDay = `COALESCE(t.due_date, (t.due_at AT TIME ZONE 'Asia/Makassar')::date)`

var (
	summaryColumns = `t.id::text, t.number, t.title, t.status, t.priority, t.kind, ` + PersonJSON("c") + `, ` + PersonJSON("a") + `,
		CASE WHEN r.id IS NOT NULL THEN ` + PersonJSON("r") + ` END, t.due_date::text, t.due_at,
		CASE WHEN e.id IS NOT NULL THEN jsonb_build_object('id', e.id, 'title', e.title, 'is_archived', e.archived_at IS NOT NULL) END, ` + Overdue + `,
		(SELECT jsonb_build_object('done', count(*) FILTER (WHERE is_checked), 'total', count(*)) FROM task_checklist_items WHERE task_id = t.id),
		t.completed_at, CASE WHEN f.id IS NOT NULL THEN ` + PersonJSON("f") + ` END, t.completion_method, t.archived_at,
		t.version, t.content_revision, t.created_at, t.updated_at`
	fromTasks = ` FROM tasks t JOIN users c ON c.id = t.creator_id JOIN users a ON a.id = t.assignee_id
		LEFT JOIN users r ON r.id = t.reviewer_id LEFT JOIN users f ON f.id = t.completed_by
		LEFT JOIN calendar_events e ON e.id = t.event_id `
)

type querier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func readTask(ctx context.Context, q querier, actor viewer, id string) (Task, error) {
	rows, _ := q.Query(ctx, `SELECT `+summaryColumns+`, t.description,
		(SELECT COALESCE(jsonb_agg(jsonb_build_object('id', id, 'label', label, 'is_checked', is_checked) ORDER BY position), '[]')
			FROM task_checklist_items WHERE task_id = t.id),
		(SELECT COALESCE(jsonb_agg(jsonb_build_object('id', w.id, 'round', w.round, 'status', w.status, 'note', w.note,
				'requested_by', `+PersonJSON("q")+`, 'reviewer', `+PersonJSON("v")+`,
				'requested_at', w.requested_at, 'decided_at', w.decided_at) ORDER BY w.round DESC), '[]')
			FROM task_reviews w JOIN users q ON q.id = w.requested_by JOIN users v ON v.id = w.reviewer_id
			WHERE w.task_id = t.id),
		(SELECT COALESCE(jsonb_agg(jsonb_build_object('id', f.id, 'name', f.name, 'media_type', f.media_type, 'size', f.size,
				'uploaded_by', `+PersonJSON("u")+`, 'created_at', f.created_at, 'removed_at', f.expired_at,
				'drive_id', CASE WHEN f.media_type LIKE 'video/%' AND f.expired_at IS NULL THEN f.drive_id END) ORDER BY f.created_at, f.id), '[]')
			FROM task_files f JOIN users u ON u.id = f.uploaded_by
			WHERE f.task_id = t.id AND f.status = 'ready' AND f.removed_at IS NULL)`+fromTasks+`WHERE t.id = $1`, id)
	task, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Task])
	if errors.Is(err, pgx.ErrNoRows) {
		return task, httpx.NotFound
	}
	if err != nil {
		return task, err
	}
	for i := range task.Reviews {
		review := &task.Reviews[i]
		review.RequestedAt = review.RequestedAt.UTC()
		if review.DecidedAt != nil {
			*review.DecidedAt = review.DecidedAt.UTC()
		}
	}
	for i := range task.Files {
		file := &task.Files[i]
		file.CreatedAt = file.CreatedAt.UTC()
		if file.RemovedAt != nil {
			*file.RemovedAt = file.RemovedAt.UTC()
		}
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
	assignee, reviewer, status, priority, kind, dueFrom, dueTo, search, event *string
	overdue, archived                                                         bool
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
			AND (NOT $5::boolean OR `+Overdue+`)
			AND ($6::text IS NULL OR `+dueDay+` >= $6::date)
			AND ($7::text IS NULL OR `+dueDay+` <= $7::date)
			AND ($8::text IS NULL OR t.title ILIKE $8 OR t.description ILIKE $8)
			AND ($9::timestamptz IS NULL OR (t.created_at, t.id) < ($9, $10::uuid))
			AND ($12::text IS NULL OR t.kind = $12)
			AND ($13::uuid IS NULL OR (t.reviewer_id = $13 AND t.status = 'review'))
			AND ($14::uuid IS NULL OR t.event_id = $14)
		ORDER BY t.created_at DESC, t.id DESC LIMIT $11`,
		f.archived, f.assignee, f.status, f.priority, f.overdue, f.dueFrom, f.dueTo, f.search, page.At, page.ID, page.Limit+1, f.kind, f.reviewer, f.event)
	tasks, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Summary])
	for i := range tasks {
		finish(&tasks[i], actor)
	}
	return tasks, err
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

var activityColumns = `l.id::text, jsonb_build_object('id', t.id, 'number', t.number, 'title', t.title), ` + PersonJSON("u") + `, l.action, l.created_at`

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
	Review     int `json:"review"`
	Done       int `json:"done"`
	Overdue    int `json:"overdue"`
}

// UpcomingEvent adalah agenda tim yang belum berakhir dan mulai dalam 30 hari.
type UpcomingEvent struct {
	ID        string     `json:"id"`
	Title     string     `json:"title"`
	Category  string     `json:"category"`
	Scale     string     `json:"scale"`
	IsAllDay  bool       `json:"is_all_day"`
	StartDate *string    `json:"start_date"`
	EndDate   *string    `json:"end_date"`
	StartsAt  *time.Time `json:"starts_at"`
	EndsAt    *time.Time `json:"ends_at"`
	IsOngoing bool       `json:"is_ongoing"`
}

// shortcut: 50 event terdekat, cukup untuk satu tim; tambah halaman bila agenda 30 hari melebihinya.
func (s *Service) upcoming(ctx context.Context) ([]UpcomingEvent, error) {
	rows, _ := s.pool.Query(ctx, `
		SELECT id::text, title, category, scale, is_all_day, start_date::text, end_date::text, starts_at, ends_at, start <= now()
		FROM calendar_events, LATERAL (SELECT
			COALESCE(starts_at, start_date::timestamp AT TIME ZONE 'Asia/Makassar') AS start,
			COALESCE(ends_at, end_date::timestamp AT TIME ZONE 'Asia/Makassar') AS finish) span
		WHERE archived_at IS NULL AND finish > now()
			AND start < ((now() AT TIME ZONE 'Asia/Makassar')::date + 31)::timestamp AT TIME ZONE 'Asia/Makassar'
		ORDER BY start, id LIMIT 50`)
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (UpcomingEvent, error) {
		event, err := pgx.RowToStructByPos[UpcomingEvent](row)
		if err == nil && !event.IsAllDay {
			*event.StartsAt, *event.EndsAt = event.StartsAt.UTC(), event.EndsAt.UTC()
		}
		return event, err
	})
}

type Dashboard struct {
	Counts     Counts          `json:"counts"`
	Events     []UpcomingEvent `json:"events"`
	Activities []Activity      `json:"activities"`
}

func (s *Service) dashboard(ctx context.Context, assignee *string) (Dashboard, error) {
	rows, _ := s.pool.Query(ctx, `
		SELECT count(*) FILTER (WHERE t.status = 'todo'), count(*) FILTER (WHERE t.status = 'in_progress'),
			count(*) FILTER (WHERE t.status = 'review'), count(*) FILTER (WHERE t.status = 'done'), count(*) FILTER (WHERE `+Overdue+`)
		FROM tasks t WHERE t.archived_at IS NULL AND ($1::uuid IS NULL OR t.assignee_id = $1)`, assignee)
	counts, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Counts])
	if err != nil {
		return Dashboard{}, err
	}
	recent, err := s.activities(ctx, httpx.Page{Limit: 19}) // LIMIT 20
	if recent == nil {
		recent = []Activity{}
	}
	if err != nil {
		return Dashboard{}, err
	}
	events, err := s.upcoming(ctx)
	if events == nil {
		events = []UpcomingEvent{}
	}
	return Dashboard{counts, events, recent}, err
}
