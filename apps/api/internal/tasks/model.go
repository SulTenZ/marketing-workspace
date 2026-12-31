// Package tasks menjalankan aturan pekerjaan tim: CRUD, izin, checklist, komentar, file,
// dan state machine penyelesaian serta review.
package tasks

import (
	"time"

	"unggulmart/marketing-workspace/apps/api/internal/command"
)

const (
	maxTitle       = 160
	maxDescription = 20000
	maxLabel       = 500
	maxChecklist   = 100
)

type Person struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
	IsActive    bool   `json:"is_active"`
}

type Progress struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

// EventRef adalah event terkait; tugas tetap berjalan walau eventnya diarsipkan.
type EventRef struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	IsArchived bool   `json:"is_archived"`
}

// Summary adalah bentuk task pada daftar dan papan.
type Summary struct {
	ID               string     `json:"id"`
	Number           int64      `json:"number"`
	Title            string     `json:"title"`
	Status           string     `json:"status"`
	Priority         string     `json:"priority"`
	Kind             string     `json:"kind"`
	Creator          Person     `json:"creator"`
	Assignee         Person     `json:"assignee"`
	Reviewer         *Person    `json:"reviewer"`
	DueDate          *string    `json:"due_date"`
	DueAt            *time.Time `json:"due_at"`
	Event            *EventRef  `json:"event"`
	IsOverdue        bool       `json:"is_overdue"`
	Checklist        Progress   `json:"checklist"`
	CompletedAt      *time.Time `json:"completed_at"`
	CompletedBy      *Person    `json:"completed_by"`
	CompletionMethod *string    `json:"completion_method"`
	ArchivedAt       *time.Time `json:"archived_at"`
	Version          int64      `json:"version"`
	ContentRevision  int64      `json:"content_revision"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`

	// RequiresReview dihitung dari tipe tugas dan role PIC saat ini.
	RequiresReview bool     `json:"requires_review" db:"-"`
	AllowedActions []Action `json:"allowed_actions" db:"-"`
	// NeedsOverrideReason: pembaca adalah Supervisor di luar pembuat dan PIC.
	NeedsOverrideReason bool `json:"needs_override_reason" db:"-"`
}

type Task struct {
	Summary
	Description string   `json:"description"`
	Items       []Item   `json:"checklist_items"`
	Reviews     []Review `json:"reviews"` // putaran terbaru lebih dulu
	Files       []File   `json:"files"`
}

type Review struct {
	ID          string     `json:"id"`
	Round       int        `json:"round"`
	Status      string     `json:"status"`
	RequestedBy Person     `json:"requested_by"`
	Reviewer    Person     `json:"reviewer"`
	Note        *string    `json:"note"`
	RequestedAt time.Time  `json:"requested_at"`
	DecidedAt   *time.Time `json:"decided_at"`
}

type Item struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	IsChecked bool   `json:"is_checked"`
}

// File berisi file siap; RemovedAt terisi bila video sudah dihapus otomatis.
type File struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	MediaType  string     `json:"media_type"`
	Size       int64      `json:"size"`
	UploadedBy Person     `json:"uploaded_by"`
	CreatedAt  time.Time  `json:"created_at"`
	RemovedAt  *time.Time `json:"removed_at"`
	// DriveID hanya terisi untuk video, yang ditonton langsung dari Google.
	DriveID *string `json:"drive_id"`
}

type Comment struct {
	ID        string     `json:"id"`
	Author    Person     `json:"author"`
	Body      string     `json:"body"`
	CreatedAt time.Time  `json:"created_at"`
	EditedAt  *time.Time `json:"edited_at"`
	CanEdit   bool       `json:"can_edit"`
	CanDelete bool       `json:"can_delete"`
}

type CreateInput struct {
	Title       string  `json:"title"`
	Description string  `json:"description"`
	AssigneeID  *string `json:"assignee_id"`
	Priority    *string `json:"priority"`
	Kind        *string `json:"kind"`
	DueDate     *string `json:"due_date"`
	DueAt       *string `json:"due_at"`
	EventID     *string `json:"event_id"`
}

type UpdateInput struct {
	ExpectedVersion int64                    `json:"expected_version"`
	OverrideReason  string                   `json:"admin_override_reason"`
	Title           command.Optional[string] `json:"title"`
	Description     command.Optional[string] `json:"description"`
	AssigneeID      command.Optional[string] `json:"assignee_id"`
	Priority        command.Optional[string] `json:"priority"`
	Kind            command.Optional[string] `json:"kind"`
	DueDate         command.Optional[string] `json:"due_date"`
	DueAt           command.Optional[string] `json:"due_at"`
	EventID         command.Optional[string] `json:"event_id"`
}

// content adalah field task yang dapat diubah pengguna.
type content struct {
	Title, Description, AssigneeID, Priority, Kind string
	DueDate                                        *string
	DueAt                                          *time.Time
	EventID                                        *string
}

func (t *Task) content() content {
	c := content{t.Title, t.Description, t.Assignee.ID, t.Priority, t.Kind, t.DueDate, t.DueAt, nil}
	if t.Event != nil {
		c.EventID = &t.Event.ID
	}
	return c
}

func (c content) check(fields map[string]string) {
	command.CheckText(fields, "title", c.Title, 1, maxTitle)
	command.CheckText(fields, "description", c.Description, 0, maxDescription)
	if !command.ValidUUID(c.AssigneeID) {
		fields["assignee_id"] = "Pilih penanggung jawab yang aktif."
	}
	if c.Priority != "low" && c.Priority != "medium" && c.Priority != "high" {
		fields["priority"] = "Pilih prioritas Rendah, Sedang, atau Tinggi."
	}
	switch c.Kind {
	case "content", "flyer", "document", "other":
	default:
		fields["kind"] = "Pilih tipe Konten, Flyer, Dokumen, atau Lainnya."
	}
	if c.EventID != nil && !command.ValidUUID(*c.EventID) {
		fields["event_id"] = "Pilih event yang masih aktif."
	}
	if c.DueDate != nil {
		if !command.ValidDate(*c.DueDate) {
			fields["due_date"] = "Tanggal tenggat tidak valid."
		}
		if c.DueAt != nil {
			fields["due_date"] = "Pilih tanggal saja atau tanggal dengan jam, tidak keduanya."
		}
	}
}

func (c content) data() map[string]any {
	out := map[string]any{
		"title": c.Title, "description": c.Description, "assignee_id": c.AssigneeID, "priority": c.Priority, "kind": c.Kind,
		"due_date": nil, "due_at": nil, "event_id": nil,
	}
	if c.DueDate != nil {
		out["due_date"] = *c.DueDate
	}
	if c.DueAt != nil {
		out["due_at"] = c.DueAt.UTC().Format(time.RFC3339)
	}
	if c.EventID != nil {
		out["event_id"] = *c.EventID
	}
	return out
}
