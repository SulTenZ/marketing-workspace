package users

import (
	"encoding/json"
	"net/http"
	"net/url"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"unggulmart/marketing-workspace/apps/api/internal/auth"
	"unggulmart/marketing-workspace/apps/api/internal/platform/httpx"
)

type Summary struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
	IsActive    bool   `json:"is_active"`
}

func (s *Service) HandleList(w http.ResponseWriter, r *http.Request) {
	page, accounts, err := s.list(r)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	// Email dan username tidak dibagikan ke pengguna biasa; cursor memakai data akun.
	summaries := make([]listed, len(accounts))
	for i, a := range accounts {
		summaries[i] = listed{Summary{a.ID, a.DisplayName, a.Role, a.IsActive}, a.CreatedAt}
	}
	httpx.WritePage(w, page, summaries, func(l listed) (time.Time, string) { return l.at, l.ID })
}

type listed struct {
	Summary
	at time.Time
}

func (s *Service) HandleAdminList(w http.ResponseWriter, r *http.Request) {
	page, accounts, err := s.list(r)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.WritePage(w, page, accounts, func(a Account) (time.Time, string) { return a.CreatedAt, a.ID })
}

func (s *Service) list(r *http.Request) (httpx.Page, []Account, error) {
	query := r.URL.Query()
	page, err := httpx.ParsePage(query)
	if err != nil {
		return page, nil, err
	}
	var active *bool
	switch value := query.Get("active"); {
	case !query.Has("active"):
	case value == "true" || value == "false":
		wanted := value == "true"
		active = &wanted
	default:
		return page, nil, httpx.InvalidQuery
	}
	rows, _ := s.pool.Query(r.Context(), `
		SELECT `+accountColumns+` FROM users
		WHERE ($1::boolean IS NULL OR is_active = $1)
			AND ($2::timestamptz IS NULL OR (created_at, id) > ($2, $3::uuid))
		ORDER BY created_at, id LIMIT $4`, active, page.At, page.ID, page.Limit+1)
	accounts, err := pgx.CollectRows(rows, scanAccount)
	return page, accounts, err
}

func (s *Service) HandleCreate(w http.ResponseWriter, r *http.Request) {
	var input CreateInput
	cmd, ok := command(w, r, &input)
	if !ok {
		return
	}
	account, err := s.Create(r.Context(), cmd, input)
	respond(w, r, http.StatusCreated, account, err)
}

func (s *Service) HandleUpdate(w http.ResponseWriter, r *http.Request) {
	var input UpdateInput
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	cmd, ok := command(w, r, &input)
	if !ok {
		return
	}
	account, err := s.Update(r.Context(), cmd, id, input)
	respond(w, r, http.StatusOK, account, err)
}

func (s *Service) HandleResetPassword(w http.ResponseWriter, r *http.Request) {
	var input struct {
		TemporaryPassword string `json:"temporary_password"`
		ExpectedVersion   int64  `json:"expected_version"`
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	cmd, ok := command(w, r, &input)
	if !ok {
		return
	}
	account, err := s.ResetPassword(r.Context(), cmd, id, input.TemporaryPassword, input.ExpectedVersion)
	respond(w, r, http.StatusOK, account, err)
}

func (s *Service) HandleSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.Settings(r.Context())
	respond(w, r, http.StatusOK, settings, err)
}

func (s *Service) HandleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var input struct {
		DefaultReminderTime string `json:"default_reminder_time"`
		ExpectedVersion     int64  `json:"expected_version"`
	}
	cmd, ok := command(w, r, &input)
	if !ok {
		return
	}
	settings, err := s.UpdateSettings(r.Context(), cmd, input.DefaultReminderTime, input.ExpectedVersion)
	respond(w, r, http.StatusOK, settings, err)
}

type AuditLog struct {
	ID            string          `json:"id"`
	ActorID       *string         `json:"actor_id"`
	SubjectUserID *string         `json:"subject_user_id"`
	EntityType    string          `json:"entity_type"`
	Action        string          `json:"action"`
	BeforeData    json.RawMessage `json:"before_data"`
	AfterData     json.RawMessage `json:"after_data"`
	Reason        *string         `json:"reason"`
	RequestID     string          `json:"request_id"`
	CreatedAt     time.Time       `json:"created_at"`
}

func (s *Service) HandleAudit(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	page, err := httpx.ParsePage(query)
	actor, action, from, to, ok := auditFilter(query)
	if err != nil || !ok {
		httpx.WriteError(w, r, httpx.InvalidQuery)
		return
	}
	// Rentang tanggal mengikuti hari kalender WITA, bukan timezone server.
	rows, _ := s.pool.Query(r.Context(), `
		SELECT id::text, actor_id::text, subject_user_id::text, entity_type, action, before_data, after_data, reason, request_id, created_at
		FROM audit_logs
		WHERE ($1::uuid IS NULL OR actor_id = $1)
			AND ($2::text IS NULL OR action = $2)
			AND ($3::text IS NULL OR created_at >= $3::date::timestamp AT TIME ZONE 'Asia/Makassar')
			AND ($4::text IS NULL OR created_at < ($4::date + 1)::timestamp AT TIME ZONE 'Asia/Makassar')
			AND ($5::timestamptz IS NULL OR (created_at, id) < ($5, $6::uuid))
		ORDER BY created_at DESC, id DESC LIMIT $7`, actor, action, from, to, page.At, page.ID, page.Limit+1)
	logs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (AuditLog, error) {
		entry, err := pgx.RowToStructByPos[AuditLog](row)
		entry.CreatedAt = entry.CreatedAt.UTC()
		return entry, err
	})
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.WritePage(w, page, logs, func(l AuditLog) (time.Time, string) { return l.CreatedAt, l.ID })
}

func auditFilter(query url.Values) (actor, action, from, to *string, ok bool) {
	optional := func(name string, valid func(string) bool) *string {
		if !query.Has(name) {
			return nil
		}
		value := query.Get(name)
		ok = ok && valid(value)
		return &value
	}
	date := func(value string) bool { _, err := time.Parse(time.DateOnly, value); return err == nil }
	ok = true
	actor = optional("actor_id", validUUID)
	action = optional("action", func(v string) bool { return v != "" && len(v) <= 100 && utf8.ValidString(v) })
	from, to = optional("from", date), optional("to", date)
	return actor, action, from, to, ok
}

// command membaca body beserta Idempotency-Key; false berarti error sudah dikirim.
func command(w http.ResponseWriter, r *http.Request, input any) (Command, bool) {
	key := r.Header.Get("Idempotency-Key")
	if !validUUID(key) {
		httpx.Fail(w, r, httpx.Invalid(map[string]string{"Idempotency-Key": "Header wajib berupa UUID."}))
		return Command{}, false
	}
	if code := httpx.DecodeJSON(w, r, input); code != "" {
		httpx.WriteError(w, r, code)
		return Command{}, false
	}
	return Command{Actor: auth.Current(r.Context()), Key: key, Route: r.Method + " " + r.URL.Path, Payload: input}, true
}

func pathID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := chi.URLParam(r, "id")
	if !validUUID(id) {
		httpx.WriteError(w, r, httpx.NotFound)
		return "", false
	}
	return id, true
}

// validUUID hanya menerima bentuk 36 karakter agar cocok dengan kontrak.
func validUUID(value string) bool {
	_, err := uuid.Parse(value)
	return err == nil && len(value) == 36
}

func respond(w http.ResponseWriter, r *http.Request, status int, data any, err error) {
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.WriteData(w, status, data)
}
