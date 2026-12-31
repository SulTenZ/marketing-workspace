package events

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"unggulmart/marketing-workspace/apps/api/internal/platform/httpx"
	"unggulmart/marketing-workspace/apps/api/internal/tasks"
)

var selectEvents = `SELECT e.id::text, e.title, e.category, e.scale, ` + tasks.PersonJSON("c") + `, ` + tasks.PersonJSON("p") + `,
	e.location, e.is_all_day, e.start_date::text, e.end_date::text, e.starts_at, e.ends_at,
	(SELECT jsonb_build_object('done', count(*) FILTER (WHERE status = 'done'), 'total', count(*))
		FROM tasks WHERE event_id = e.id AND archived_at IS NULL),
	e.archived_at, e.version, e.created_at, e.updated_at, e.description
	FROM calendar_events e JOIN users c ON c.id = e.creator_id JOIN users p ON p.id = e.pic_id `

type querier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func scanEvent(actor viewer) pgx.RowToFunc[Event] {
	return func(row pgx.CollectableRow) (Event, error) {
		event, err := pgx.RowToStructByPos[Event](row)
		event.CreatedAt, event.UpdatedAt = event.CreatedAt.UTC(), event.UpdatedAt.UTC()
		for _, at := range []*time.Time{event.StartsAt, event.EndsAt, event.ArchivedAt} {
			if at != nil {
				*at = at.UTC()
			}
		}
		actor.describe(&event)
		return event, err
	}
}

func readEvent(ctx context.Context, q querier, actor viewer, id string) (Event, error) {
	rows, _ := q.Query(ctx, selectEvents+`WHERE e.id = $1`, id)
	event, err := pgx.CollectExactlyOneRow(rows, scanEvent(actor))
	if errors.Is(err, pgx.ErrNoRows) {
		err = httpx.NotFound
	}
	return event, err
}

type filter struct {
	start, end, pic *string
	archived        bool
}

func (s *Service) list(ctx context.Context, actor viewer, f filter, page httpx.Page) ([]Event, error) {
	rows, _ := s.pool.Query(ctx, selectEvents+`
		WHERE (e.archived_at IS NOT NULL) = $1
			AND ($2::text IS NULL OR COALESCE(e.ends_at, e.end_date::timestamp AT TIME ZONE 'Asia/Makassar') > $2::date::timestamp AT TIME ZONE 'Asia/Makassar')
			AND ($3::text IS NULL OR COALESCE(e.starts_at, e.start_date::timestamp AT TIME ZONE 'Asia/Makassar') < $3::date::timestamp AT TIME ZONE 'Asia/Makassar')
			AND ($4::uuid IS NULL OR e.pic_id = $4)
			AND ($5::timestamptz IS NULL OR (e.created_at, e.id) < ($5, $6::uuid))
		ORDER BY e.created_at DESC, e.id DESC LIMIT $7`, f.archived, f.start, f.end, f.pic, page.At, page.ID, page.Limit+1)
	return pgx.CollectRows(rows, scanEvent(actor))
}

type History struct {
	ID         string          `json:"id"`
	Actor      tasks.Person    `json:"actor"`
	Action     string          `json:"action"`
	Reason     *string         `json:"reason"`
	BeforeData json.RawMessage `json:"before_data"`
	AfterData  json.RawMessage `json:"after_data"`
	CreatedAt  time.Time       `json:"created_at"`
}

func (s *Service) history(ctx context.Context, eventID string, page httpx.Page) ([]History, error) {
	rows, _ := s.pool.Query(ctx, `
		SELECT l.id::text, `+tasks.PersonJSON("u")+`, l.action, l.reason, l.before_data, l.after_data, l.created_at
		FROM audit_logs l JOIN users u ON u.id = l.actor_id
		WHERE l.event_id = $1 AND ($2::timestamptz IS NULL OR (l.created_at, l.id) < ($2, $3::uuid))
		ORDER BY l.created_at DESC, l.id DESC LIMIT $4`, eventID, page.At, page.ID, page.Limit+1)
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (History, error) {
		item, err := pgx.RowToStructByPos[History](row)
		item.CreatedAt = item.CreatedAt.UTC()
		return item, err
	})
}
