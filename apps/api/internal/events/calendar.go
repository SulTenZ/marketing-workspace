package events

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"unggulmart/marketing-workspace/apps/api/internal/command"
	"unggulmart/marketing-workspace/apps/api/internal/platform/httpx"
	"unggulmart/marketing-workspace/apps/api/internal/tasks"
)

// maxCalendarDays membatasi rentang satu permintaan (PRD 17.1).
const maxCalendarDays = 93

var categories = []string{"event", "promo", "content", "meeting", "general", "task"}

// CalendarItem adalah proyeksi event atau tenggat tugas. Start dan End berupa tanggal WITA
// (akhir eksklusif) bila AllDay, selain itu instant UTC; tenggat berjam tidak punya End.
type CalendarItem struct {
	ID         string       `json:"id"`
	SourceType string       `json:"source_type"`
	SourceID   string       `json:"source_id"`
	Title      string       `json:"title"`
	Start      string       `json:"start"`
	End        *string      `json:"end"`
	AllDay     bool         `json:"all_day"`
	Category   string       `json:"category"`
	Pic        tasks.Person `json:"pic"`
	Status     *string      `json:"status"`
	IsOverdue  bool         `json:"is_overdue"`
	URL        string       `json:"url"`
}

type Calendar struct {
	Items      []CalendarItem `json:"items"`
	HijriDates []HijriDate    `json:"hijri_dates"`
}

const utcFormat = `'YYYY-MM-DD"T"HH24:MI:SS"Z"'`

// $1 dan $2 adalah batas tanggal WITA; bentuk timestamptz dan date dipisah agar index terpakai.
var selectCalendar = `
	SELECT 'event:' || e.id, 'event', e.id::text, e.title,
		COALESCE(e.start_date::text, to_char(e.starts_at AT TIME ZONE 'UTC', ` + utcFormat + `)) AS start,
		COALESCE(e.end_date::text, to_char(e.ends_at AT TIME ZONE 'UTC', ` + utcFormat + `)),
		e.is_all_day, e.category, ` + tasks.PersonJSON("p") + `, NULL, false, '/events/' || e.id
	FROM calendar_events e JOIN users p ON p.id = e.pic_id
	WHERE e.archived_at IS NULL AND e.category = ANY ($3) AND ($4::uuid IS NULL OR e.pic_id = $4)
		AND ((e.starts_at < $2::date::timestamp AT TIME ZONE 'Asia/Makassar' AND e.ends_at > $1::date::timestamp AT TIME ZONE 'Asia/Makassar')
			OR (e.start_date < $2::date AND e.end_date > $1::date))
	UNION ALL
	SELECT 'task:' || t.id, 'task', t.id::text, t.title,
		COALESCE(t.due_date::text, to_char(t.due_at AT TIME ZONE 'UTC', ` + utcFormat + `)),
		(t.due_date + 1)::text, t.due_date IS NOT NULL, 'task', ` + tasks.PersonJSON("a") + `, t.status, ` + tasks.Overdue + `, '/tasks/' || t.id
	FROM tasks t JOIN users a ON a.id = t.assignee_id
	WHERE t.archived_at IS NULL AND 'task' = ANY ($3) AND ($4::uuid IS NULL OR t.assignee_id = $4)
		AND ((t.due_at >= $1::date::timestamp AT TIME ZONE 'Asia/Makassar' AND t.due_at < $2::date::timestamp AT TIME ZONE 'Asia/Makassar')
			OR (t.due_date >= $1::date AND t.due_date < $2::date))
	ORDER BY start, 1`

func (s *Service) calendar(ctx context.Context, start, end time.Time, wanted []string, pic *string) (Calendar, error) {
	rows, _ := s.pool.Query(ctx, selectCalendar, start.Format(time.DateOnly), end.Format(time.DateOnly), wanted, pic)
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[CalendarItem])
	if items == nil {
		items = []CalendarItem{}
	}
	return Calendar{items, hijriDates(start, end)}, err
}

func (s *Service) handleCalendar(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	from, to := query.Get("start"), query.Get("end")
	ok := command.ValidDate(from) && command.ValidDate(to)
	start, _ := time.Parse(time.DateOnly, from)
	end, _ := time.Parse(time.DateOnly, to)
	ok = ok && end.After(start) && !end.After(start.AddDate(0, 0, maxCalendarDays))
	wanted := query["category"]
	for _, category := range wanted {
		ok = ok && slices.Contains(categories, category)
	}
	if len(wanted) == 0 {
		wanted = categories
	}
	var pic *string
	if query.Has("pic_id") {
		id := query.Get("pic_id")
		pic, ok = &id, ok && command.ValidUUID(id)
	}
	if !ok {
		httpx.WriteError(w, r, httpx.InvalidQuery)
		return
	}
	calendar, err := s.calendar(r.Context(), start, end, wanted, pic)
	command.Respond(w, r, http.StatusOK, calendar, err)
}
