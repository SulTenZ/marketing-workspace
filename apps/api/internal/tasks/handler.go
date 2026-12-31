package tasks

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"unggulmart/marketing-workspace/apps/api/internal/auth"
	"unggulmart/marketing-workspace/apps/api/internal/command"
	"unggulmart/marketing-workspace/apps/api/internal/platform/httpx"
)

// Mount memasang endpoint task pada router yang sudah mewajibkan sesi.
func (s *Service) Mount(r chi.Router, base string) {
	r.Get(base+"/dashboard", s.handleDashboard)
	r.Get(base+"/activities", s.handleActivities)
	r.Get(base+"/tasks", s.handleList)
	r.Post(base+"/tasks", s.handleCreate)
	task := base + "/tasks/{id}"
	r.Get(task, s.handleGet)
	r.Patch(task, s.handleUpdate)
	r.Post(task+"/start", s.transition(Start))
	r.Post(task+"/return-to-todo", s.transition(ReturnToTodo))
	r.Post(task+"/complete", s.transition(Complete))
	r.Post(task+"/archive", s.transition(Archive))
	r.Post(task+"/restore", s.transition(Restore))
	r.Post(task+"/reopen", s.transition(Reopen))
	r.Post(task+"/request-review", s.handleRequestReview)
	r.Post(task+"/reviews/{review_id}/approve", s.decide(Approve))
	r.Post(task+"/reviews/{review_id}/request-changes", s.decide(RequestChanges))
	r.Post(task+"/reviews/{review_id}/cancel", s.decide(CancelReview))
	r.Get(task+"/activity", s.handleHistory)
	r.Get(task+"/comments", s.handleComments)
	r.Post(task+"/comments", s.handleAddComment)
	r.Patch(task+"/comments/{comment_id}", s.handleUpdateComment)
	r.Delete(task+"/comments/{comment_id}", s.handleDeleteComment)
	r.Post(task+"/checklist", s.handleAddItem)
	r.Put(task+"/checklist/order", s.handleReorder)
	r.Patch(task+"/checklist/{item_id}", s.handleUpdateItem)
	r.Delete(task+"/checklist/{item_id}", s.handleDelete("item_id", s.DeleteItem))
	r.Get(task+"/links", s.handleLinks)
	r.Post(task+"/links", s.handleAddLink)
	r.Delete(task+"/links/{link_id}", s.handleDelete("link_id", s.DeleteLink))
}

func reader(r *http.Request) viewer {
	user := auth.Current(r.Context()).User
	return viewer{user.ID, user.Role == "supervisor"}
}

func (s *Service) handleList(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.ParsePage(r.URL.Query())
	f, ok := parseFilter(r.URL.Query(), reader(r).id)
	if err != nil || !ok {
		httpx.WriteError(w, r, httpx.InvalidQuery)
		return
	}
	tasks, err := s.list(r.Context(), reader(r), f, page)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.WritePage(w, page, tasks, func(t Summary) (time.Time, string) { return t.CreatedAt, t.ID })
}

func parseFilter(query url.Values, me string) (f filter, ok bool) {
	ok = true
	optional := func(name string, valid func(string) bool) *string {
		if !query.Has(name) {
			return nil
		}
		value := query.Get(name)
		ok = ok && valid(value)
		return &value
	}
	oneOf := func(values ...string) func(string) bool {
		return func(value string) bool {
			for _, v := range values {
				if v == value {
					return true
				}
			}
			return false
		}
	}
	date := func(value string) bool { _, err := time.Parse(time.DateOnly, value); return err == nil }
	flag := func(name string) bool { v := optional(name, oneOf("true", "false")); return v != nil && *v == "true" }

	f.assignee = optional("assignee_id", command.ValidUUID)
	if flag("reviewing") {
		f.reviewer = &me
	}
	// Default tim adalah "Tugas Saya" (PRD 6.1); filter PIC atau reviewer menggantikannya.
	if scope := optional("scope", oneOf("mine", "team")); f.assignee == nil && f.reviewer == nil && (scope == nil || *scope == "mine") {
		f.assignee = &me
	}
	f.status = optional("status", oneOf("todo", "in_progress", "review", "done"))
	f.priority = optional("priority", oneOf("low", "medium", "high"))
	f.kind = optional("kind", oneOf("content", "flyer", "document", "other"))
	f.dueFrom, f.dueTo = optional("due_from", date), optional("due_to", date)
	f.overdue, f.archived = flag("overdue"), flag("archived")
	f.search = optional("q", func(v string) bool {
		n := utf8.RuneCountInString(v)
		return utf8.ValidString(v) && !strings.ContainsRune(v, 0) && n >= 2 && n <= 200 && strings.TrimSpace(v) != ""
	})
	return f, ok
}

func (s *Service) handleGet(w http.ResponseWriter, r *http.Request) {
	id, ok := command.PathID(w, r, "id")
	if !ok {
		return
	}
	task, err := readTask(r.Context(), s.pool, reader(r), id)
	command.Respond(w, r, http.StatusOK, task, err)
}

func (s *Service) handleLinks(w http.ResponseWriter, r *http.Request) {
	id, ok := command.PathID(w, r, "id")
	if !ok {
		return
	}
	task, err := readTask(r.Context(), s.pool, reader(r), id)
	command.Respond(w, r, http.StatusOK, task.Links, err)
}

func (s *Service) handleCreate(w http.ResponseWriter, r *http.Request) {
	var input CreateInput
	cmd, ok := command.Read(w, r, &input)
	if !ok {
		return
	}
	task, err := s.Create(r.Context(), cmd, input)
	command.Respond(w, r, http.StatusCreated, task, err)
}

func (s *Service) handleUpdate(w http.ResponseWriter, r *http.Request) {
	var input UpdateInput
	id, cmd, ok := target(w, r, &input)
	if !ok {
		return
	}
	task, err := s.Update(r.Context(), cmd, id, input)
	command.Respond(w, r, http.StatusOK, task, err)
}

func (s *Service) transition(action Action) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			ExpectedVersion int64  `json:"expected_version"`
			Reason          string `json:"reason"`
		}
		id, cmd, ok := target(w, r, &input)
		if !ok {
			return
		}
		task, err := s.Transition(r.Context(), cmd, id, action, input.ExpectedVersion, input.Reason)
		command.Respond(w, r, http.StatusOK, task, err)
	}
}

func (s *Service) handleRequestReview(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ExpectedVersion int64  `json:"expected_version"`
		ReviewerID      string `json:"reviewer_id"`
	}
	id, cmd, ok := target(w, r, &input)
	if !ok {
		return
	}
	task, err := s.RequestReview(r.Context(), cmd, id, input.ReviewerID, input.ExpectedVersion)
	command.Respond(w, r, http.StatusOK, task, err)
}

func (s *Service) decide(action Action) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			ExpectedVersion int64  `json:"expected_version"`
			Note            string `json:"note"`
			Reason          string `json:"reason"`
		}
		id, cmd, ok := target(w, r, &input)
		if !ok {
			return
		}
		reviewID, ok := command.PathID(w, r, "review_id")
		if !ok {
			return
		}
		note := ""
		switch action {
		case RequestChanges:
			note = input.Note
		case CancelReview:
			note = input.Reason
		}
		task, err := s.Decide(r.Context(), cmd, id, reviewID, action, input.ExpectedVersion, note)
		command.Respond(w, r, http.StatusOK, task, err)
	}
}

func (s *Service) handleAddItem(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Label           string `json:"label"`
		ExpectedVersion int64  `json:"expected_version"`
		OverrideReason  string `json:"admin_override_reason"`
	}
	id, cmd, ok := target(w, r, &input)
	if !ok {
		return
	}
	task, err := s.AddItem(r.Context(), cmd, id, input.Label, input.ExpectedVersion, input.OverrideReason)
	command.Respond(w, r, http.StatusCreated, task, err)
}

func (s *Service) handleUpdateItem(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Label           *string `json:"label"`
		IsChecked       *bool   `json:"is_checked"`
		ExpectedVersion int64   `json:"expected_version"`
		OverrideReason  string  `json:"admin_override_reason"`
	}
	id, cmd, ok := target(w, r, &input)
	if !ok {
		return
	}
	itemID, ok := command.PathID(w, r, "item_id")
	if !ok {
		return
	}
	task, err := s.UpdateItem(r.Context(), cmd, id, itemID, input.Label, input.IsChecked, input.ExpectedVersion, input.OverrideReason)
	command.Respond(w, r, http.StatusOK, task, err)
}

func (s *Service) handleReorder(w http.ResponseWriter, r *http.Request) {
	var input struct {
		OrderedIDs      []string `json:"ordered_ids"`
		ExpectedVersion int64    `json:"expected_version"`
		OverrideReason  string   `json:"admin_override_reason"`
	}
	id, cmd, ok := target(w, r, &input)
	if !ok {
		return
	}
	task, err := s.ReorderItems(r.Context(), cmd, id, input.OrderedIDs, input.ExpectedVersion, input.OverrideReason)
	command.Respond(w, r, http.StatusOK, task, err)
}

func (s *Service) handleAddLink(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Label           string `json:"label"`
		URL             string `json:"url"`
		ExpectedVersion int64  `json:"expected_version"`
		OverrideReason  string `json:"admin_override_reason"`
	}
	id, cmd, ok := target(w, r, &input)
	if !ok {
		return
	}
	task, err := s.AddLink(r.Context(), cmd, id, input.Label, input.URL, input.ExpectedVersion, input.OverrideReason)
	command.Respond(w, r, http.StatusCreated, task, err)
}

// handleDelete membaca versi dari If-Match karena DELETE tidak memiliki body. Alasan
// override dikirim percent-encoded di header agar tidak tercatat pada log URL.
func (s *Service) handleDelete(param string, remove deleteFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := command.PathID(w, r, "id")
		if !ok {
			return
		}
		childID, ok := command.PathID(w, r, param)
		if !ok {
			return
		}
		version, _ := strconv.ParseInt(strings.Trim(r.Header.Get("If-Match"), `"`), 10, 64)
		reason, err := url.PathUnescape(r.Header.Get("X-Admin-Override-Reason"))
		if err != nil || !utf8.ValidString(reason) {
			httpx.Fail(w, r, httpx.Invalid(map[string]string{"admin_override_reason": "Alasan tidak valid."}))
			return
		}
		cmd, ok := command.Read(w, r, nil)
		if !ok {
			return
		}
		cmd.Payload = []any{version, reason}
		task, err := remove(r.Context(), cmd, id, childID, version, reason)
		command.Respond(w, r, http.StatusOK, task, err)
	}
}

func (s *Service) handleComments(w http.ResponseWriter, r *http.Request) {
	id, page, ok := s.childPage(w, r)
	if !ok {
		return
	}
	comments, err := s.comments(r.Context(), reader(r), id, page)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.WritePage(w, page, comments, func(c Comment) (time.Time, string) { return c.CreatedAt, c.ID })
}

func (s *Service) handleAddComment(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Body string `json:"body"`
	}
	id, cmd, ok := target(w, r, &input)
	if !ok {
		return
	}
	comment, err := s.AddComment(r.Context(), cmd, id, input.Body)
	command.Respond(w, r, http.StatusCreated, comment, err)
}

func (s *Service) handleUpdateComment(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Body string `json:"body"`
	}
	id, cmd, ok := target(w, r, &input)
	if !ok {
		return
	}
	commentID, ok := command.PathID(w, r, "comment_id")
	if !ok {
		return
	}
	comment, err := s.UpdateComment(r.Context(), cmd, id, commentID, input.Body)
	command.Respond(w, r, http.StatusOK, comment, err)
}

func (s *Service) handleDeleteComment(w http.ResponseWriter, r *http.Request) {
	id, cmd, ok := target(w, r, nil)
	if !ok {
		return
	}
	commentID, ok := command.PathID(w, r, "comment_id")
	if !ok {
		return
	}
	if err := s.DeleteComment(r.Context(), cmd, id, commentID); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) handleHistory(w http.ResponseWriter, r *http.Request) {
	id, page, ok := s.childPage(w, r)
	if !ok {
		return
	}
	history, err := s.history(r.Context(), id, page)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.WritePage(w, page, history, func(h History) (time.Time, string) { return h.CreatedAt, h.ID })
}

func (s *Service) handleActivities(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.ParsePage(r.URL.Query())
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	activities, err := s.activities(r.Context(), page)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.WritePage(w, page, activities, func(a Activity) (time.Time, string) { return a.CreatedAt, a.ID })
}

func (s *Service) handleDashboard(w http.ResponseWriter, r *http.Request) {
	me := reader(r).id
	assignee := &me
	switch r.URL.Query().Get("scope") {
	case "", "mine":
	case "team":
		assignee = nil
	default:
		httpx.WriteError(w, r, httpx.InvalidQuery)
		return
	}
	dashboard, err := s.dashboard(r.Context(), assignee)
	command.Respond(w, r, http.StatusOK, dashboard, err)
}

// childPage memastikan task ada agar ID salah tidak terlihat seperti daftar kosong.
func (s *Service) childPage(w http.ResponseWriter, r *http.Request) (string, httpx.Page, bool) {
	id, ok := command.PathID(w, r, "id")
	if !ok {
		return "", httpx.Page{}, false
	}
	page, err := httpx.ParsePage(r.URL.Query())
	if err == nil {
		var exists bool
		if err = s.pool.QueryRow(r.Context(), `SELECT EXISTS (SELECT FROM tasks WHERE id = $1)`, id).Scan(&exists); err == nil && !exists {
			err = httpx.NotFound
		}
	}
	if err != nil {
		httpx.Fail(w, r, err)
		return "", page, false
	}
	return id, page, true
}

func target(w http.ResponseWriter, r *http.Request, input any) (string, command.Command, bool) {
	id, ok := command.PathID(w, r, "id")
	if !ok {
		return "", command.Command{}, false
	}
	cmd, ok := command.Read(w, r, input)
	return id, cmd, ok
}
