package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"uuid"

	"unggulmart/marketing-workspace/apps/api/internal/testutil"
)

type account struct {
	ID                 string
	Role               string
	Version            int64
	IsActive           bool `json:"is_active"`
	MustChangePassword bool `json:"must_change_password"`
}

func (r reply) account(t *testing.T) (out account) {
	t.Helper()
	if err := json.Unmarshal(r.Data, &out); err != nil {
		t.Fatal(err, r.body)
	}
	return out
}

func (c *client) mutate(method, path, body string) reply {
	c.h.t.Helper()
	return c.do(method, path, body, "Idempotency-Key", uuid.New().String())
}

func signedIn(h *harness, username, role string) (*client, string) {
	id := h.user(username, role, false)
	c := &client{h: h}
	c.login(username, testPassword).want(h.t, 200, "")
	return c, id
}

const newUser = `{"username":"baru","email":"baru@example.invalid","display_name":"Pengguna Baru","role":"staff","temporary_password":"sementara sekali"}`

func TestAdminAccessRequiresSupervisorWithOwnPassword(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	staff, _ := signedIn(h, "staf", "staff")
	h.user("sementara", "supervisor", true)
	temporary, anonymous := &client{h: h}, &client{h: h}
	temporary.login("sementara", testPassword).want(t, 200, "")
	id := uuid.New().String()
	for _, route := range [][3]string{
		{"GET", "/admin/users", ""}, {"POST", "/admin/users", newUser},
		{"PATCH", "/admin/users/" + id, `{"expected_version":1,"role":"supervisor"}`},
		{"POST", "/admin/users/" + id + "/reset-password", `{"expected_version":1,"temporary_password":"sementara sekali"}`},
		{"GET", "/admin/settings", ""}, {"PATCH", "/admin/settings", `{"expected_version":1,"default_reminder_time":"08:00"}`},
		{"GET", "/admin/audit", ""},
	} {
		staff.mutate(route[0], route[1], route[2]).want(t, 403, "FORBIDDEN")
		temporary.mutate(route[0], route[1], route[2]).want(t, 403, "PASSWORD_CHANGE_REQUIRED")
		anonymous.mutate(route[0], route[1], route[2]).want(t, 401, "SESSION_INVALID")
	}
	temporary.do("GET", "/users", "").want(t, 403, "PASSWORD_CHANGE_REQUIRED")
	if out := staff.do("GET", "/users", "").want(t, 200, ""); strings.Contains(out.body, "example.invalid") || strings.Contains(out.body, "username") {
		t.Fatal("data administrasi terbuka untuk Staff")
	}
}

func TestCreateUserIsIdempotentAndForcesPasswordChange(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	admin, adminID := signedIn(h, "admin", "supervisor")
	key := uuid.New().String()
	first := admin.do("POST", "/admin/users", newUser, "Idempotency-Key", key).want(t, 201, "").account(t)
	if again := admin.do("POST", "/admin/users", newUser, "Idempotency-Key", key).want(t, 201, "").account(t); again != first || !first.MustChangePassword {
		t.Fatal(first, again)
	}
	admin.do("POST", "/admin/users", strings.Replace(newUser, "staff", "supervisor", 1), "Idempotency-Key", key).want(t, 409, "IDEMPOTENCY_CONFLICT")
	if out := admin.mutate("POST", "/admin/users", strings.Replace(newUser, `"baru"`, `"BARU"`, 1)).want(t, 409, "IDENTIFIER_TAKEN"); out.Error.Fields["username"] == "" {
		t.Fatal(out.body)
	}
	if out := admin.mutate("POST", "/admin/users", `{"username":"a@b","email":"x","display_name":" ","role":"owner","temporary_password":"lima5"}`).want(t, 422, "VALIDATION_FAILED"); len(out.Error.Fields) != 5 {
		t.Fatal(out.body)
	}
	admin.do("POST", "/admin/users", newUser).want(t, 422, "VALIDATION_FAILED")
	admin.mutate("POST", "/admin/users", strings.Replace(newUser, "{", `{"is_active":false,`, 1)).want(t, 400, "INVALID_JSON")

	created := &client{h: h}
	created.login("baru", "sementara sekali").want(t, 200, "")
	created.do("GET", "/users", "").want(t, 403, "PASSWORD_CHANGE_REQUIRED")

	audit := admin.do("GET", "/admin/audit?action=user.create&actor_id="+adminID, "").want(t, 200, "")
	if strings.Count(audit.body, `"action":"user.create"`) != 1 {
		t.Fatal(audit.body)
	}
	if raw := testutil.Scalar(t, h.owner, `SELECT string_agg(a::text, '') FROM audit_logs a`); strings.Contains(raw, "sementara") || strings.Contains(raw, "argon2id") || strings.Contains(raw, "example.invalid") {
		t.Fatal("rahasia masuk audit")
	}
}

func TestUpdateUserVersionAndSessions(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	admin, _ := signedIn(h, "admin", "supervisor")
	staff, id := signedIn(h, "staf", "staff")
	path := "/admin/users/" + id

	// Perubahan profil tidak mengeluarkan pengguna.
	key := uuid.New().String()
	rename := `{"expected_version":1,"display_name":"Nama Baru","email":null}`
	if out := admin.do("PATCH", path, rename, "Idempotency-Key", key).want(t, 200, ""); out.account(t).Version != 2 || !strings.Contains(out.body, `"email":null`) {
		t.Fatal(out.body)
	}
	staff.do("GET", "/auth/me", "").want(t, 200, "")
	// Replay tetap sukses walau versinya sudah naik; permintaan baru dengan versi lama ditolak.
	admin.do("PATCH", path, rename, "Idempotency-Key", key).want(t, 200, "")
	admin.mutate("PATCH", path, rename).want(t, 409, "VERSION_CONFLICT")
	admin.mutate("PATCH", path, `{"expected_version":2}`).want(t, 422, "VALIDATION_FAILED")
	admin.mutate("PATCH", path, `{"expected_version":2,"username":null}`).want(t, 422, "VALIDATION_FAILED")
	admin.mutate("PATCH", "/admin/users/"+uuid.New().String(), rename).want(t, 404, "NOT_FOUND")
	admin.mutate("PATCH", "/admin/users/bukan-uuid", rename).want(t, 404, "NOT_FOUND")

	admin.mutate("PATCH", path, `{"expected_version":2,"role":"supervisor"}`).want(t, 200, "")
	staff.do("GET", "/auth/me", "").want(t, 401, "SESSION_INVALID")
	staff.login("staf", testPassword).want(t, 200, "")
	admin.mutate("PATCH", path, `{"expected_version":3,"is_active":false}`).want(t, 200, "")
	staff.do("GET", "/auth/me", "").want(t, 401, "SESSION_INVALID")
	staff.login("staf", testPassword).want(t, 401, "INVALID_CREDENTIALS")
	if out := admin.do("GET", "/admin/users?active=false", "").want(t, 200, ""); strings.Count(out.body, `"username"`) != 1 {
		t.Fatal(out.body)
	}
}

func TestResetPasswordRevokesSessions(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	admin, _ := signedIn(h, "admin", "supervisor")
	staff, id := signedIn(h, "staf", "staff")
	out := admin.mutate("POST", "/admin/users/"+id+"/reset-password", `{"expected_version":1,"temporary_password":"sementara sekali"}`).want(t, 200, "")
	if !out.account(t).MustChangePassword {
		t.Fatal(out.body)
	}
	staff.do("GET", "/auth/me", "").want(t, 401, "SESSION_INVALID")
	staff.login("staf", testPassword).want(t, 401, "INVALID_CREDENTIALS")
	staff.login("staf", "sementara sekali").want(t, 200, "")
}

func TestLastSupervisorSurvivesConcurrentDemotion(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	a, idA := signedIn(h, "satu", "supervisor")
	b, idB := signedIn(h, "dua", "supervisor")
	var wg sync.WaitGroup
	var outA, outB reply
	wg.Go(func() { outA = a.mutate("PATCH", "/admin/users/"+idB, `{"expected_version":1,"role":"staff"}`) })
	wg.Go(func() { outB = b.mutate("PATCH", "/admin/users/"+idA, `{"expected_version":1,"is_active":false}`) })
	wg.Wait()
	if (outA.status == 200) == (outB.status == 200) {
		t.Fatalf("%d %d", outA.status, outB.status)
	}
	last, id := a, idA
	if outB.status == 200 {
		last, id = b, idB
	}
	for _, change := range []string{`"role":"staff"`, `"is_active":false`} {
		last.mutate("PATCH", "/admin/users/"+id, `{"expected_version":1,`+change+`}`).want(t, 409, "LAST_SUPERVISOR")
	}
	if testutil.Scalar(t, h.owner, `SELECT count(*) FROM users WHERE is_active AND role = 'supervisor'`) != "1" {
		t.Fatal("Supervisor terakhir hilang")
	}
}

func TestSettings(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	admin, id := signedIn(h, "admin", "supervisor")
	if out := admin.do("GET", "/admin/settings", "").want(t, 200, ""); !strings.Contains(out.body, `"default_reminder_time":"09:00"`) {
		t.Fatal(out.body)
	}
	key := uuid.New().String()
	const body = `{"default_reminder_time":"08:30","expected_version":1}`
	for range 2 {
		if out := admin.do("PATCH", "/admin/settings", body, "Idempotency-Key", key).want(t, 200, ""); !strings.Contains(out.body, `"08:30"`) || !strings.Contains(out.body, `"version":2`) || !strings.Contains(out.body, id) {
			t.Fatal(out.body)
		}
	}
	admin.mutate("PATCH", "/admin/settings", body).want(t, 409, "VERSION_CONFLICT")
	admin.mutate("PATCH", "/admin/settings", `{"default_reminder_time":"24:00","expected_version":2}`).want(t, 422, "VALIDATION_FAILED")
}

func TestPaginationAndAuditDates(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	admin, _ := signedIn(h, "admin", "supervisor")
	for i := range 4 {
		h.user(fmt.Sprintf("staf%d", i), "staff", false)
	}
	// Timestamp sama memaksa urutan memakai id.
	testutil.Exec(t, h.owner, `UPDATE users SET created_at = '2026-12-30T00:00:00Z'`)
	seen, path := map[string]bool{}, "/admin/users?limit=2"
	for range 3 {
		out := admin.do("GET", path, "").want(t, 200, "")
		var body struct {
			Data []account
			Page struct {
				Next *string `json:"next_cursor"`
			}
		}
		_ = json.Unmarshal([]byte(out.body), &body)
		for _, a := range body.Data {
			seen[a.ID] = true
		}
		if body.Page.Next == nil {
			break
		}
		path = "/admin/users?limit=2&cursor=" + *body.Page.Next
	}
	if len(seen) != 5 {
		t.Fatalf("%d akun terbaca", len(seen))
	}

	// 16:00 UTC adalah awal hari berikutnya di WITA.
	testutil.Exec(t, h.owner, `INSERT INTO audit_logs (id, entity_type, action, request_id, created_at) VALUES
		(gen_random_uuid(), 'uji', 'uji.sebelum', 'r', '2026-01-01T15:59:59Z'), (gen_random_uuid(), 'uji', 'uji.sesudah', 'r', '2026-01-01T16:00:00Z')`)
	if out := admin.do("GET", "/admin/audit?from=2026-01-02&to=2026-01-02", "").want(t, 200, ""); !strings.Contains(out.body, "uji.sesudah") || strings.Contains(out.body, "uji.sebelum") {
		t.Fatal(out.body)
	}
	for _, query := range []string{"limit=0", "limit=101", "cursor=rusak", "from=2026-13-01", "actor_id=x", "action="} {
		admin.do("GET", "/admin/audit?"+query, "").want(t, 400, "INVALID_QUERY")
	}
	admin.do("GET", "/admin/users?active=ya", "").want(t, 400, "INVALID_QUERY")
}

func TestAdminMutationsAreRateLimited(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	admin, _ := signedIn(h, "admin", "supervisor")
	for range 20 {
		admin.mutate("PATCH", "/admin/settings", `{"default_reminder_time":"08:30","expected_version":9}`).want(t, 409, "VERSION_CONFLICT")
	}
	admin.mutate("PATCH", "/admin/settings", `{"default_reminder_time":"08:30","expected_version":9}`).want(t, 429, "RATE_LIMITED")
}
