package events

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"unggulmart/marketing-workspace/apps/api/internal/auth"
	"unggulmart/marketing-workspace/apps/api/internal/command"
	"unggulmart/marketing-workspace/apps/api/internal/platform/httpx"
)

// Mount memasang endpoint event pada router yang sudah mewajibkan sesi. Daftar tugas
// terkait dilayani package tasks.
func (s *Service) Mount(r chi.Router, base string) {
	r.Get(base+"/calendar", s.handleCalendar)
	r.Get(base+"/events", s.handleList)
	r.Post(base+"/events", s.handleCreate)
	event := base + "/events/{id}"
	r.Get(event, s.handleGet)
	r.Patch(event, s.handleUpdate)
	r.Post(event+"/archive", s.transition(Archive))
	r.Post(event+"/restore", s.transition(Restore))
	r.Get(event+"/activity", s.handleHistory)
}

func reader(r *http.Request) viewer {
	user := auth.Current(r.Context()).User
	return viewer{user.ID, user.Role == "supervisor"}
}

func (s *Service) handleList(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	page, err := httpx.ParsePage(query)
	f, ok := filter{archived: query.Get("archived") == "true"}, err == nil
	for name, param := range map[string]struct {
		target **string
		valid  func(string) bool
	}{
		"start": {&f.start, command.ValidDate}, "end": {&f.end, command.ValidDate}, "pic_id": {&f.pic, command.ValidUUID},
		"archived": {new(*string), func(v string) bool { return v == "true" || v == "false" }},
	} {
		if query.Has(name) {
			value := query.Get(name)
			*param.target, ok = &value, ok && param.valid(value)
		}
	}
	if !ok {
		httpx.WriteError(w, r, httpx.InvalidQuery)
		return
	}
	events, err := s.list(r.Context(), reader(r), f, page)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.WritePage(w, page, events, func(e Event) (time.Time, string) { return e.CreatedAt, e.ID })
}

func (s *Service) handleCreate(w http.ResponseWriter, r *http.Request) {
	var input CreateInput
	cmd, ok := command.Read(w, r, &input)
	if !ok {
		return
	}
	event, err := s.Create(r.Context(), cmd, input)
	command.Respond(w, r, http.StatusCreated, event, err)
}

func (s *Service) handleGet(w http.ResponseWriter, r *http.Request) {
	id, ok := command.PathID(w, r, "id")
	if !ok {
		return
	}
	event, err := readEvent(r.Context(), s.pool, reader(r), id)
	command.Respond(w, r, http.StatusOK, event, err)
}

func (s *Service) handleUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := command.PathID(w, r, "id")
	if !ok {
		return
	}
	var input UpdateInput
	cmd, ok := command.Read(w, r, &input)
	if !ok {
		return
	}
	event, err := s.Update(r.Context(), cmd, id, input)
	command.Respond(w, r, http.StatusOK, event, err)
}

func (s *Service) transition(action Action) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := command.PathID(w, r, "id")
		if !ok {
			return
		}
		var input struct {
			ExpectedVersion int64  `json:"expected_version"`
			Reason          string `json:"reason"`
		}
		cmd, ok := command.Read(w, r, &input)
		if !ok {
			return
		}
		event, err := s.Transition(r.Context(), cmd, id, action, input.ExpectedVersion, input.Reason)
		command.Respond(w, r, http.StatusOK, event, err)
	}
}

func (s *Service) handleHistory(w http.ResponseWriter, r *http.Request) {
	id, ok := command.PathID(w, r, "id")
	if !ok {
		return
	}
	page, err := httpx.ParsePage(r.URL.Query())
	if err == nil {
		// ID salah tidak boleh terlihat seperti riwayat kosong.
		_, err = readEvent(r.Context(), s.pool, reader(r), id)
	}
	var history []History
	if err == nil {
		history, err = s.history(r.Context(), id, page)
	}
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.WritePage(w, page, history, func(h History) (time.Time, string) { return h.CreatedAt, h.ID })
}
