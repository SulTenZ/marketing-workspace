// Package events menjalankan agenda tim: CRUD, izin, arsip, dan proyeksi kalender.
package events

import (
	"time"

	"unggulmart/marketing-workspace/apps/api/internal/command"
	"unggulmart/marketing-workspace/apps/api/internal/platform/httpx"
	"unggulmart/marketing-workspace/apps/api/internal/tasks"
)

type Action string

const (
	Edit    Action = "edit"
	Archive Action = "archive"
	Restore Action = "restore"
)

type Event struct {
	ID       string       `json:"id"`
	Title    string       `json:"title"`
	Category string       `json:"category"`
	Scale    string       `json:"scale"`
	Creator  tasks.Person `json:"creator"`
	Pic      tasks.Person `json:"pic"`
	Location string       `json:"location"`
	IsAllDay bool         `json:"is_all_day"`
	// StartDate dan EndDate adalah tanggal WITA; akhir eksklusif.
	StartDate   *string        `json:"start_date"`
	EndDate     *string        `json:"end_date"`
	StartsAt    *time.Time     `json:"starts_at"`
	EndsAt      *time.Time     `json:"ends_at"`
	Progress    tasks.Progress `json:"progress"`
	ArchivedAt  *time.Time     `json:"archived_at"`
	Version     int64          `json:"version"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	Description string         `json:"description"`

	AllowedActions []Action `json:"allowed_actions" db:"-"`
	// NeedsOverrideReason: pembaca adalah Supervisor di luar pembuat dan PIC.
	NeedsOverrideReason bool `json:"needs_override_reason" db:"-"`
}

type CreateInput struct {
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Category    string  `json:"category"`
	Scale       string  `json:"scale"`
	PicID       *string `json:"pic_id"`
	Location    string  `json:"location"`
	IsAllDay    bool    `json:"is_all_day"`
	StartDate   *string `json:"start_date"`
	EndDate     *string `json:"end_date"`
	StartsAt    *string `json:"starts_at"`
	EndsAt      *string `json:"ends_at"`
}

type UpdateInput struct {
	ExpectedVersion int64                    `json:"expected_version"`
	OverrideReason  string                   `json:"admin_override_reason"`
	Title           command.Optional[string] `json:"title"`
	Description     command.Optional[string] `json:"description"`
	Category        command.Optional[string] `json:"category"`
	Scale           command.Optional[string] `json:"scale"`
	PicID           command.Optional[string] `json:"pic_id"`
	Location        command.Optional[string] `json:"location"`
	IsAllDay        command.Optional[bool]   `json:"is_all_day"`
	StartDate       command.Optional[string] `json:"start_date"`
	EndDate         command.Optional[string] `json:"end_date"`
	StartsAt        command.Optional[string] `json:"starts_at"`
	EndsAt          command.Optional[string] `json:"ends_at"`
}

// content adalah field event yang dapat diubah pengguna.
type content struct {
	title, description, category, scale, picID, location string
	allDay                                               bool
	startDate, endDate                                   *string
	startsAt, endsAt                                     *time.Time
}

func (e *Event) content() content {
	return content{e.Title, e.Description, e.Category, e.Scale, e.Pic.ID, e.Location, e.IsAllDay, e.StartDate, e.EndDate, e.StartsAt, e.EndsAt}
}

func (c content) check(fields map[string]string) {
	command.CheckText(fields, "title", c.title, 1, 160)
	command.CheckText(fields, "description", c.description, 0, 20000)
	command.CheckText(fields, "location", c.location, 0, 500)
	switch c.category {
	case "event", "promo", "content", "meeting", "general":
	default:
		fields["category"] = "Pilih kategori event."
	}
	if c.scale != "large" && c.scale != "small" {
		fields["scale"] = "Pilih event besar atau kecil."
	}
	if !command.ValidUUID(c.picID) {
		fields["pic_id"] = inactivePic
	}
	note := func(name, message string) {
		if fields[name] == "" {
			fields[name] = message
		}
	}
	if c.allDay {
		if c.startsAt != nil || c.endsAt != nil {
			note("starts_at", "Event seharian tidak memakai jam.")
		}
		if c.startDate == nil || !command.ValidDate(*c.startDate) {
			note("start_date", "Tanggal mulai tidak valid.")
		}
		if c.endDate == nil || !command.ValidDate(*c.endDate) {
			note("end_date", "Tanggal selesai tidak valid.")
		} else if c.startDate != nil && *c.endDate <= *c.startDate {
			// Bentuk YYYY-MM-DD berurutan seperti tanggalnya.
			note("end_date", "Tanggal selesai tidak boleh sebelum tanggal mulai.")
		}
		return
	}
	if c.startDate != nil || c.endDate != nil {
		note("start_date", "Event berjam memakai waktu mulai dan selesai.")
	}
	if c.startsAt == nil {
		note("starts_at", "Waktu mulai wajib diisi.")
	}
	if c.endsAt == nil {
		note("ends_at", "Waktu selesai wajib diisi.")
	} else if c.startsAt != nil && !c.endsAt.After(*c.startsAt) {
		note("ends_at", "Waktu selesai harus setelah waktu mulai.")
	}
}

func (c content) data() map[string]any {
	out := map[string]any{
		"title": c.title, "description": c.description, "category": c.category, "scale": c.scale, "pic_id": c.picID,
		"location": c.location, "is_all_day": c.allDay, "start_date": nil, "end_date": nil, "starts_at": nil, "ends_at": nil,
	}
	for name, day := range map[string]*string{"start_date": c.startDate, "end_date": c.endDate} {
		if day != nil {
			out[name] = *day
		}
	}
	for name, at := range map[string]*time.Time{"starts_at": c.startsAt, "ends_at": c.endsAt} {
		if at != nil {
			out[name] = at.UTC().Format(time.RFC3339)
		}
	}
	return out
}

// viewer adalah actor sebagaimana tersimpan di database saat aksi berjalan.
type viewer struct {
	id         string
	supervisor bool
}

func (v viewer) owns(e *Event) bool { return v.id == e.Creator.ID || v.id == e.Pic.ID }

// permits dipakai mutasi maupun allowed_actions; penolakan izin mendahului error state.
func (v viewer) permits(e *Event, action Action) error {
	if !v.owns(e) && !v.supervisor {
		return httpx.Forbidden
	}
	if action == Restore {
		if e.ArchivedAt == nil {
			return httpx.InvalidTransition
		}
		return nil
	}
	if e.ArchivedAt != nil {
		return httpx.EventArchived
	}
	return nil
}

func (v viewer) describe(e *Event) {
	e.AllowedActions = []Action{}
	for _, action := range []Action{Edit, Archive, Restore} {
		if v.permits(e, action) == nil {
			e.AllowedActions = append(e.AllowedActions, action)
		}
	}
	e.NeedsOverrideReason = v.supervisor && !v.owns(e)
}
