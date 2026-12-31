// Package tasks menjalankan aturan pekerjaan tim: CRUD, izin, checklist, komentar, link,
// dan state machine penyelesaian serta review.
package tasks

import (
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"unggulmart/marketing-workspace/apps/api/internal/command"
)

const (
	maxTitle       = 160
	maxDescription = 20000
	maxText        = 5000 // komentar dan alasan
	maxLabel       = 500
	maxLinkLabel   = 160
	maxURL         = 2048
	maxChecklist   = 100
	maxLinks       = 20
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
	Links       []Link   `json:"links"`
	Reviews     []Review `json:"reviews"` // putaran terbaru lebih dulu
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

type Link struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	URL   string `json:"url"`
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
}

// content adalah field task yang dapat diubah pengguna.
type content struct {
	Title, Description, AssigneeID, Priority, Kind string
	DueDate                                        *string
	DueAt                                          *time.Time
}

func (t *Task) content() content {
	return content{t.Title, t.Description, t.Assignee.ID, t.Priority, t.Kind, t.DueDate, t.DueAt}
}

func (c content) check(fields map[string]string) {
	checkText(fields, "title", c.Title, 1, maxTitle)
	checkText(fields, "description", c.Description, 0, maxDescription)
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
	if c.DueDate != nil {
		// Tahun dibatasi agar tanggal selalu dapat disimpan dan ditampilkan ulang.
		if day, err := time.Parse(time.DateOnly, *c.DueDate); err != nil || day.Year() < 2000 {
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
		"due_date": nil, "due_at": nil,
	}
	if c.DueDate != nil {
		out["due_date"] = *c.DueDate
	}
	if c.DueAt != nil {
		out["due_at"] = c.DueAt.UTC().Format(time.RFC3339)
	}
	return out
}

// diff hanya menyisakan field yang berubah.
func diff(before, after map[string]any) (map[string]any, map[string]any) {
	old, next := map[string]any{}, map[string]any{}
	for name, value := range after {
		if before[name] != value {
			old[name], next[name] = before[name], value
		}
	}
	return old, next
}

func parseInstant(fields map[string]string, raw *string) *time.Time {
	if raw == nil {
		return nil
	}
	at, err := time.Parse(time.RFC3339, *raw)
	if err != nil || at.Year() < 2000 || at.Year() > 9998 {
		fields["due_at"] = "Waktu tenggat tidak valid."
		return nil
	}
	// Presisi detik: tenggat diisi per menit dan dibandingkan kembali saat edit.
	at = at.UTC().Truncate(time.Second)
	return &at
}

func checkText(fields map[string]string, name, value string, min, max int) {
	n := utf8.RuneCountInString(value)
	switch {
	case min > 0 && strings.TrimSpace(value) == "":
		fields[name] = "Wajib diisi."
	case n > max:
		fields[name] = "Terlalu panjang."
	}
}

func checkURL(fields map[string]string, value string) {
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" ||
		!strings.HasPrefix(value, parsed.Scheme+"://") || strings.ContainsFunc(value, func(r rune) bool { return r <= ' ' }) {
		fields["url"] = "Gunakan alamat lengkap yang diawali https:// atau http://."
	} else if utf8.RuneCountInString(value) > maxURL {
		fields["url"] = "Terlalu panjang."
	}
}

func checkVersion(fields map[string]string, version int64) {
	if version < 1 {
		fields["expected_version"] = "Versi data wajib diisi."
	}
}
