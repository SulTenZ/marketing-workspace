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

type taskReply struct {
	ID, Status, Title string
	Number, Version   int64
	Revision          int64 `json:"content_revision"`
	IsOverdue         bool  `json:"is_overdue"`
	Assignee          struct{ ID string }
	CompletedBy       *struct{ ID string } `json:"completed_by"`
	Method            *string              `json:"completion_method"`
	CompletedAt       *string              `json:"completed_at"`
	Actions           []string             `json:"allowed_actions"`
	Items             []struct {
		ID, Label string
		IsChecked bool `json:"is_checked"`
	} `json:"checklist_items"`
	Links []struct{ ID, URL string }

	Kind           string
	RequiresReview bool                 `json:"requires_review"`
	Reviewer       *struct{ ID string } `json:"reviewer"`
	Reviews        []struct {
		ID, Status string
		Round      int
		Note       *string
	}
}

func (r reply) task(t *testing.T) (out taskReply) {
	t.Helper()
	if err := json.Unmarshal(r.Data, &out); err != nil {
		t.Fatal(err, r.body)
	}
	return out
}

func (c *client) newTask(assignee, extra string) taskReply {
	c.h.t.Helper()
	return c.mutate("POST", "/tasks", fmt.Sprintf(`{"title":"Uji","assignee_id":"%s"%s}`, assignee, extra)).want(c.h.t, 201, "").task(c.h.t)
}

func (c *client) act(task taskReply, action, extra string) reply {
	c.h.t.Helper()
	return c.mutate("POST", "/tasks/"+task.ID+"/"+action, fmt.Sprintf(`{"expected_version":%d%s}`, task.Version, extra))
}

func count(t *testing.T, h *harness, query string) string {
	t.Helper()
	return testutil.Scalar(t, h.owner, `SELECT count(*) FROM `+query)
}

const because = `,"reason":"Alasan uji"`

func TestBothRolesCompleteDirectly(t *testing.T) {
	h := newHarness(t)
	alvin, alvinID := signedIn(h, "alvin", "staff")
	sultan, sultanID := signedIn(h, "sultan", "supervisor")
	for _, pic := range []struct {
		*client
		id string
	}{{alvin, alvinID}, {sultan, sultanID}} {
		// Tanpa assignee_id, PIC adalah pembuat dan tidak ada inbox untuk diri sendiri.
		task := pic.mutate("POST", "/tasks", `{"title":"Distribusi flyer"}`).want(t, 201, "").task(t)
		if task.Status != "todo" || task.Assignee.ID != pic.id || task.Version != 1 || task.Method != nil {
			t.Fatalf("%+v", task)
		}
		pic.act(task, "complete", "").want(t, 409, "INVALID_TRANSITION")
		task = pic.act(task, "start", "").want(t, 200, "").task(t)
		pic.act(task, "start", "").want(t, 409, "INVALID_TRANSITION")
		done := pic.act(task, "complete", "").want(t, 200, "").task(t)
		if done.Status != "done" || done.CompletedBy == nil || done.CompletedBy.ID != pic.id || *done.Method != "direct" || done.CompletedAt == nil || done.Version != 3 || done.Revision != 1 {
			t.Fatalf("%+v", done)
		}
		pic.mutate("PATCH", "/tasks/"+task.ID, `{"expected_version":3,"title":"Baru"}`).want(t, 409, "REOPEN_REQUIRED")
		pic.mutate("POST", "/tasks/"+task.ID+"/comments", `{"body":"Tetap boleh"}`).want(t, 201, "")
	}
	if n := count(t, h, "notifications"); n != "0" {
		t.Fatal("self-assignment membuat inbox", n)
	}
	if got := testutil.Scalar(t, h.owner, `SELECT string_agg(action, ',' ORDER BY created_at) FROM task_activity_logs WHERE actor_id = '`+alvinID+`'`); got != "task.create,task.start,task.complete,comment.add" {
		t.Fatal(got)
	}
	// Status dan metadata tidak dapat disisipkan klien.
	for _, body := range []string{`{"title":"x","status":"done"}`, `{"title":"x","creator_id":"` + sultanID + `"}`, `{"title":"x","requires_review":true}`} {
		alvin.mutate("POST", "/tasks", body).want(t, 400, "INVALID_JSON")
	}
}

func TestTaskValidation(t *testing.T) {
	h := newHarness(t)
	c, id := signedIn(h, "alvin", "staff")
	for _, test := range [][2]string{
		{`{"title":"  "}`, "title"}, {`{"title":"` + strings.Repeat("é", 161) + `"}`, "title"},
		{`{"title":"x","description":"` + strings.Repeat("a", 20001) + `"}`, "description"},
		{`{"title":"x","priority":"urgent"}`, "priority"}, {`{"title":"x","assignee_id":"x"}`, "assignee_id"},
		{`{"title":"x","assignee_id":"` + uuid.New().String() + `"}`, "assignee_id"},
		{`{"title":"x","due_date":"2026-02-30"}`, "due_date"}, {`{"title":"x","due_at":"2026-02-01T10:00:00"}`, "due_at"},
		{`{"title":"x","due_date":"2026-02-01","due_at":"2026-02-01T10:00:00+08:00"}`, "due_date"},
	} {
		if out := c.mutate("POST", "/tasks", test[0]).want(t, 422, "VALIDATION_FAILED"); out.Error.Fields[test[1]] == "" || len(out.Error.Fields) != 1 {
			t.Error(test[0][:min(80, len(test[0]))], out.Error.Fields)
		}
	}
	c.do("POST", "/tasks", `{"title":"x"}`).want(t, 422, "VALIDATION_FAILED")
	task := c.newTask(id, `,"due_at":"2026-11-07T17:00:00+08:00"`)
	path := "/tasks/" + task.ID
	// Mengganti jenis tenggat wajib mengosongkan yang lama.
	c.mutate("PATCH", path, `{"expected_version":1,"due_date":"2026-11-08"}`).want(t, 422, "VALIDATION_FAILED")
	if out := c.mutate("PATCH", path, `{"expected_version":1,"due_date":"2026-11-08","due_at":null}`).want(t, 200, ""); !strings.Contains(out.body, `"due_date":"2026-11-08","due_at":null`) {
		t.Fatal(out.body)
	}
	c.mutate("PATCH", path, `{"expected_version":2,"title":null}`).want(t, 422, "VALIDATION_FAILED")
	// Tanpa perubahan nyata, versi dan history tetap.
	if out := c.mutate("PATCH", path, `{"expected_version":2,"title":"Uji"}`).want(t, 200, "").task(t); out.Version != 2 {
		t.Fatal(out.Version)
	}
	c.do("GET", "/tasks/"+uuid.New().String(), "").want(t, 404, "NOT_FOUND")
	c.do("GET", "/tasks/x", "").want(t, 404, "NOT_FOUND")
	c.do("GET", "/tasks/"+uuid.New().String()+"/comments", "").want(t, 404, "NOT_FOUND")
}

func TestTaskPermissionsAndOverride(t *testing.T) {
	h := newHarness(t)
	alvin, alvinID := signedIn(h, "alvin", "staff")
	sultan, _ := signedIn(h, "sultan", "supervisor")
	other, _ := signedIn(h, "lain", "staff")
	task := alvin.newTask(alvinID, "")
	path := "/tasks/" + task.ID
	item := alvin.mutate("POST", path+"/checklist", `{"label":"Satu","expected_version":1}`).want(t, 201, "").task(t).Items[0].ID

	other.do("GET", path, "").want(t, 200, "")
	other.mutate("POST", path+"/comments", `{"body":"Halo"}`).want(t, 201, "")
	mutations := [][3]string{
		{"PATCH", path, `{"expected_version":2,"title":"Curang"}`},
		{"POST", path + "/start", `{"expected_version":2}`},
		{"POST", path + "/archive", `{"expected_version":2,"reason":"x"}`},
		{"POST", path + "/checklist", `{"expected_version":2,"label":"x"}`},
		{"PATCH", path + "/checklist/" + item, `{"expected_version":2,"is_checked":true}`},
		{"PUT", path + "/checklist/order", `{"expected_version":2,"ordered_ids":["` + item + `"]}`},
		{"POST", path + "/links", `{"expected_version":2,"label":"x","url":"https://example.com"}`},
	}
	for _, m := range mutations {
		other.mutate(m[0], m[1], m[2]).want(t, 403, "FORBIDDEN")
		// Izin mendahului versi: versi basi tidak membocorkan jalur lain.
		other.mutate(m[0], m[1], strings.Replace(m[2], `:2`, `:1`, 1)).want(t, 403, "FORBIDDEN")
	}
	other.do("DELETE", path+"/checklist/"+item, "", "Idempotency-Key", uuid.New().String(), "If-Match", `"2"`).want(t, 403, "FORBIDDEN")

	// Supervisor di luar tugas wajib memberi alasan, dan tetap tidak dapat menyelesaikannya.
	sultan.mutate("POST", path+"/start", `{"expected_version":2}`).want(t, 403, "FORBIDDEN")
	if out := sultan.mutate("PATCH", path, `{"expected_version":2,"title":"Koreksi"}`).want(t, 422, "VALIDATION_FAILED"); out.Error.Fields["admin_override_reason"] == "" {
		t.Fatal(out.body)
	}
	sultan.mutate("PATCH", path, `{"expected_version":2,"title":"Koreksi","admin_override_reason":"Salah ketik"}`).want(t, 200, "")
	sultan.do("DELETE", path+"/checklist/"+item, "", "Idempotency-Key", uuid.New().String(), "If-Match", `"3"`, "X-Admin-Override-Reason", "Sudah%20tidak%20perlu").want(t, 200, "")
	if got := testutil.Scalar(t, h.owner, `SELECT string_agg(reason, ',' ORDER BY created_at) FROM task_activity_logs WHERE (after_data->>'admin_override')::boolean`); got != "Salah ketik,Sudah tidak perlu" {
		t.Fatal(got)
	}
}

func TestAssignmentInboxIsAtomicAndDeduplicated(t *testing.T) {
	h := newHarness(t)
	alvin, alvinID := signedIn(h, "alvin", "staff")
	_, sultanID := signedIn(h, "sultan", "supervisor")
	key := uuid.New().String()
	body := `{"title":"Analisis","assignee_id":"` + sultanID + `"}`

	// Retry bersamaan dengan key sama: satu tugas, satu inbox, hasil sama.
	var wg sync.WaitGroup
	out := make([]reply, 6)
	for i := range out {
		wg.Go(func() { out[i] = alvin.do("POST", "/tasks", body, "Idempotency-Key", key) })
	}
	wg.Wait()
	task := out[0].want(t, 201, "").task(t)
	for _, r := range out {
		if r.want(t, 201, "").task(t).ID != task.ID {
			t.Fatal("retry membuat tugas berbeda")
		}
	}
	if count(t, h, "tasks") != "1" || count(t, h, "notifications WHERE user_id = '"+sultanID+"' AND type = 'task_assigned'") != "1" {
		t.Fatal("duplikat")
	}
	alvin.do("POST", "/tasks", strings.Replace(body, "Analisis", "Lain", 1), "Idempotency-Key", key).want(t, 409, "IDEMPOTENCY_CONFLICT")

	// Pindah ke diri sendiri lalu kembali: hanya assignment ke orang lain yang memberi tahu.
	path := "/tasks/" + task.ID
	alvin.mutate("PATCH", path, `{"expected_version":1,"assignee_id":"`+alvinID+`"}`).want(t, 200, "")
	back := `{"expected_version":2,"assignee_id":"` + sultanID + `"}`
	key = uuid.New().String()
	for range 2 {
		// Replay tetap sukses walau versi sudah naik karena mutasi pertamanya.
		if got := alvin.do("PATCH", path, back, "Idempotency-Key", key).want(t, 200, "").task(t); got.Version != 3 {
			t.Fatal(got.Version)
		}
	}
	if n := count(t, h, "notifications"); n != "2" {
		t.Fatal(n)
	}

	// Inbox yang gagal membatalkan assignment beserta history-nya.
	testutil.Exec(t, h.owner, `ALTER TABLE notifications ADD CONSTRAINT rusak CHECK (false) NOT VALID`)
	alvin.mutate("POST", "/tasks", body).want(t, 500, "INTERNAL_ERROR")
	if count(t, h, "tasks") != "1" || count(t, h, "task_activity_logs") != "3" {
		t.Fatal("mutasi tersimpan tanpa inbox")
	}
}

func TestVersionConflictHasOneWinner(t *testing.T) {
	h := newHarness(t)
	alvin, id := signedIn(h, "alvin", "staff")
	task := alvin.newTask(id, "")
	path := "/tasks/" + task.ID
	var wg sync.WaitGroup
	out := make([]reply, 6)
	for i := range out {
		wg.Go(func() {
			out[i] = alvin.mutate("PATCH", path, fmt.Sprintf(`{"expected_version":1,"title":"Judul %d"}`, i))
		})
	}
	wg.Wait()
	won := 0
	for _, r := range out {
		if r.status == 200 {
			won++
		} else {
			r.want(t, 409, "VERSION_CONFLICT")
		}
	}
	if won != 1 || count(t, h, "task_activity_logs WHERE action = 'task.update'") != "1" {
		t.Fatalf("%d pemenang", won)
	}
}

func TestDeactivationGuardAndRace(t *testing.T) {
	h := newHarness(t)
	admin, _ := signedIn(h, "admin", "supervisor")
	alvin, alvinID := signedIn(h, "alvin", "staff")
	task := alvin.newTask(alvinID, "")
	off := func(version int) reply {
		return admin.mutate("PATCH", "/admin/users/"+alvinID, fmt.Sprintf(`{"expected_version":%d,"is_active":false}`, version))
	}
	if out := off(1).want(t, 409, "ACTIVE_RESPONSIBILITIES"); !strings.Contains(out.Error.Fields["is_active"], "TASK-1") {
		t.Fatal(out.body)
	}
	task = alvin.act(task, "start", "").want(t, 200, "").task(t)
	alvin.act(task, "complete", "").want(t, 200, "")
	archived := alvin.newTask(alvinID, "")
	archived = alvin.act(archived, "archive", because).want(t, 200, "").task(t)
	off(1).want(t, 200, "")
	alvin.do("GET", "/tasks", "").want(t, 401, "SESSION_INVALID")
	admin.mutate("POST", "/tasks", `{"title":"x","assignee_id":"`+alvinID+`"}`).want(t, 422, "VALIDATION_FAILED")
	// Memulihkan tugas terbuka tidak boleh menghidupkan tanggung jawab akun nonaktif.
	admin.act(archived, "restore", because).want(t, 409, "ASSIGNEE_INACTIVE")

	for i := range 6 {
		id := h.user(fmt.Sprintf("balap%d", i), "staff", false)
		var wg sync.WaitGroup
		var assigned, deactivated reply
		wg.Go(func() { assigned = admin.mutate("POST", "/tasks", `{"title":"Balap","assignee_id":"`+id+`"}`) })
		wg.Go(func() {
			deactivated = admin.mutate("PATCH", "/admin/users/"+id, `{"expected_version":1,"is_active":false}`)
		})
		wg.Wait()
		if (assigned.status == 201) == (deactivated.status == 200) {
			t.Fatalf("assignment %d, deaktivasi %d", assigned.status, deactivated.status)
		}
	}
	if n := count(t, h, "tasks t JOIN users u ON u.id = t.assignee_id WHERE NOT u.is_active AND t.status <> 'done' AND t.archived_at IS NULL"); n != "0" {
		t.Fatal(n, "tugas terbuka pada akun nonaktif")
	}
}

func TestChecklistLinksAndComments(t *testing.T) {
	h := newHarness(t)
	c, id := signedIn(h, "alvin", "staff")
	task := c.newTask(id, "")
	path := "/tasks/" + task.ID
	for i, label := range []string{"Satu", "Dua", "Tiga"} {
		task = c.mutate("POST", path+"/checklist", fmt.Sprintf(`{"label":"%s","expected_version":%d}`, label, i+1)).want(t, 201, "").task(t)
	}
	if task.Version != 4 || task.Revision != 4 {
		t.Fatalf("%+v", task)
	}
	a, b, d := task.Items[0].ID, task.Items[1].ID, task.Items[2].ID
	order := func(version int, ids ...string) reply {
		raw, _ := json.Marshal(ids)
		return c.mutate("PUT", path+"/checklist/order", fmt.Sprintf(`{"expected_version":%d,"ordered_ids":%s}`, version, raw))
	}
	for _, bad := range [][]string{{a, b}, {a, b, b}, {a, b, uuid.New().String()}, {a, b, "x"}, {}} {
		order(4, bad...).want(t, 422, "VALIDATION_FAILED")
	}
	if got := order(4, d, a, b).want(t, 200, "").task(t); got.Items[0].ID != d || got.Items[2].ID != b || got.Version != 5 {
		t.Fatalf("%+v", got)
	}
	task = c.act(taskReply{ID: task.ID, Version: 5}, "start", "").want(t, 200, "").task(t)
	c.mutate("PATCH", path+"/checklist/"+a, `{"expected_version":6,"is_checked":true}`).want(t, 200, "")
	c.mutate("PATCH", path+"/checklist/"+a, `{"expected_version":6,"is_checked":false}`).want(t, 409, "VERSION_CONFLICT")
	c.mutate("PATCH", path+"/checklist/"+a, `{"expected_version":7}`).want(t, 422, "VALIDATION_FAILED")
	if out := c.act(taskReply{ID: task.ID, Version: 7}, "complete", "").want(t, 409, "CHECKLIST_INCOMPLETE"); len(out.Error.Fields) != 2 || out.Error.Fields[b] != "Dua" {
		t.Fatal(out.body)
	}
	c.mutate("PATCH", path+"/checklist/"+b, `{"expected_version":7,"is_checked":true}`).want(t, 200, "")
	key := uuid.New().String()
	for range 2 {
		if got := c.do("DELETE", path+"/checklist/"+d, "", "Idempotency-Key", key, "If-Match", `"8"`).want(t, 200, "").task(t); len(got.Items) != 2 || got.Version != 9 {
			t.Fatalf("%+v", got)
		}
	}
	c.do("DELETE", path+"/checklist/"+a, "", "Idempotency-Key", uuid.New().String()).want(t, 422, "VALIDATION_FAILED")

	link := `{"label":"Hasil","url":"https://example.com/a","expected_version":%d}`
	got := c.mutate("POST", path+"/links", fmt.Sprintf(link, 9)).want(t, 201, "").task(t)
	c.mutate("POST", path+"/links", fmt.Sprintf(link, 10)).want(t, 422, "VALIDATION_FAILED")
	c.mutate("POST", path+"/links", `{"label":"x","url":"javascript:alert(1)","expected_version":10}`).want(t, 422, "VALIDATION_FAILED")
	if out := c.do("GET", path+"/links", "").want(t, 200, ""); !strings.Contains(out.body, "https://example.com/a") {
		t.Fatal(out.body)
	}
	c.do("DELETE", path+"/links/"+got.Links[0].ID, "", "Idempotency-Key", uuid.New().String(), "If-Match", `"10"`).want(t, 200, "")

	// Komentar: replay mengembalikan komentar yang sama dan versi task tetap.
	key = uuid.New().String()
	first := c.do("POST", path+"/comments", `{"body":"Catatan"}`, "Idempotency-Key", key).want(t, 201, "")
	if again := c.do("POST", path+"/comments", `{"body":"Catatan"}`, "Idempotency-Key", key).want(t, 201, ""); again.body != first.body {
		t.Fatal(again.body)
	}
	c.mutate("POST", path+"/comments", `{"body":" "}`).want(t, 422, "VALIDATION_FAILED")
	if now := c.do("GET", path, "").want(t, 200, "").task(t); now.Version != 11 || now.Revision != 10 || count(t, h, "task_comments") != "1" {
		t.Fatalf("%+v", now)
	}
	c.act(taskReply{ID: task.ID, Version: 11}, "complete", "").want(t, 200, "")

	// Batas jumlah ditegakkan server.
	full := c.newTask(id, "")
	testutil.Exec(t, h.owner, `INSERT INTO task_checklist_items (id, task_id, label, position) SELECT gen_random_uuid(), $1, 'x', n FROM generate_series(1, 100) n`, full.ID)
	c.mutate("POST", "/tasks/"+full.ID+"/checklist", `{"label":"x","expected_version":1}`).want(t, 422, "VALIDATION_FAILED")
	// Item tugas lain tidak dapat disentuh lewat tugas ini.
	c.mutate("PATCH", "/tasks/"+full.ID+"/checklist/"+a, `{"expected_version":1,"is_checked":false}`).want(t, 404, "NOT_FOUND")
}

func TestArchiveKeepsStatus(t *testing.T) {
	h := newHarness(t)
	c, id := signedIn(h, "alvin", "staff")
	task := c.act(c.newTask(id, ""), "start", "").want(t, 200, "").task(t)
	c.act(task, "return-to-todo", "").want(t, 422, "VALIDATION_FAILED")
	task = c.act(task, "archive", because).want(t, 200, "").task(t)
	c.act(task, "complete", "").want(t, 409, "TASK_ARCHIVED")
	c.mutate("POST", "/tasks/"+task.ID+"/comments", `{"body":"x"}`).want(t, 409, "TASK_ARCHIVED")
	if out := c.do("GET", "/tasks", "").want(t, 200, ""); strings.Contains(out.body, task.ID) {
		t.Fatal("arsip tampil pada daftar default")
	}
	if out := c.do("GET", "/tasks?archived=true", "").want(t, 200, ""); !strings.Contains(out.body, task.ID) {
		t.Fatal(out.body)
	}
	task = c.act(task, "restore", because).want(t, 200, "").task(t)
	if task.Status != "in_progress" {
		t.Fatal(task.Status)
	}
	c.act(task, "return-to-todo", because).want(t, 200, "")
	if out := c.do("GET", "/tasks/"+task.ID+"/activity", "").want(t, 200, ""); strings.Count(out.body, "Alasan uji") != 3 {
		t.Fatal(out.body)
	}
}

func TestListFiltersOverdueAndDashboard(t *testing.T) {
	h := newHarness(t)
	alvin, alvinID := signedIn(h, "alvin", "staff")
	_, sultanID := signedIn(h, "sultan", "supervisor")
	wita := func(offset string) string {
		return testutil.Scalar(t, h.owner, `SELECT ((now() AT TIME ZONE 'Asia/Makassar')::date + `+offset+`)::text`)
	}
	yesterday, today := wita("-1"), wita("0")
	late := alvin.newTask(alvinID, `,"due_date":"`+yesterday+`"`)
	dueToday := alvin.newTask(alvinID, `,"due_date":"`+today+`","priority":"high"`)
	timed := alvin.newTask(sultanID, `,"due_at":"2020-01-01T00:00:00+08:00","description":"Diskon 50% off"`)
	if !late.IsOverdue || dueToday.IsOverdue || !timed.IsOverdue {
		t.Fatal(late.IsOverdue, dueToday.IsOverdue, timed.IsOverdue)
	}
	ids := func(query string) string {
		out := alvin.do("GET", "/tasks?"+query, "").want(t, 200, "")
		var tasks []taskReply
		_ = json.Unmarshal(out.Data, &tasks)
		found := ""
		for _, task := range tasks {
			found += map[string]string{late.ID: "L", dueToday.ID: "H", timed.ID: "T"}[task.ID]
		}
		return found
	}
	for query, want := range map[string]string{
		"": "HL", "scope=team": "THL", "assignee_id=" + sultanID: "T", "scope=team&overdue=true": "TL",
		"priority=high": "H", "status=done": "", "scope=team&q=50%25": "T", "scope=team&q=__": "", "scope=team&q=UJI": "THL",
		"due_from=" + today: "H", "due_to=" + yesterday: "L", "scope=team&due_to=2020-01-01": "T", "scope=team&due_to=2019-12-31": "",
	} {
		if got := ids(query); got != want {
			t.Errorf("%q: got %q, want %q", query, got, want)
		}
	}
	for _, query := range []string{"scope=x", "status=x", "q=a", "q=+++", "overdue=1", "due_from=x", "assignee_id=x", "limit=0", "cursor=x", "q=%00%00"} {
		alvin.do("GET", "/tasks?"+query, "").want(t, 400, "INVALID_QUERY")
	}
	for scope, want := range map[string]string{
		"mine": `"counts":{"todo":2,"in_progress":0,"review":0,"done":0,"overdue":1}`, "team": `"counts":{"todo":3,"in_progress":0,"review":0,"done":0,"overdue":2}`,
	} {
		if out := alvin.do("GET", "/dashboard?scope="+scope, "").want(t, 200, ""); !strings.Contains(out.body, want) || strings.Count(out.body, "task.create") != 3 {
			t.Error(out.body)
		}
	}
	alvin.do("GET", "/dashboard?scope=x", "").want(t, 400, "INVALID_QUERY")
	if out := alvin.do("GET", "/activities?limit=2", "").want(t, 200, ""); !strings.Contains(out.body, `"has_more":true`) || strings.Contains(out.body, "after_data") {
		t.Fatal(out.body)
	}
	anonymous := &client{h: h}
	for _, path := range []string{"/tasks", "/dashboard", "/activities", "/tasks/" + late.ID} {
		anonymous.do("GET", path, "").want(t, 401, "SESSION_INVALID")
	}
}

func TestCommentEditAndDelete(t *testing.T) {
	h := newHarness(t)
	alvin, alvinID := signedIn(h, "alvin", "staff")
	sultan, _ := signedIn(h, "sultan", "supervisor")
	task := alvin.newTask(alvinID, "")
	path := "/tasks/" + task.ID
	type comment struct {
		ID, Body  string
		EditedAt  *string `json:"edited_at"`
		CanEdit   bool    `json:"can_edit"`
		CanDelete bool    `json:"can_delete"`
	}
	parse := func(r reply) (out comment) {
		_ = json.Unmarshal(r.Data, &out)
		return out
	}
	list := func(c *client) (out []comment) {
		_ = json.Unmarshal(c.do("GET", path+"/comments", "").want(t, 200, "").Data, &out)
		return out
	}
	mine := parse(alvin.mutate("POST", path+"/comments", `{"body":"Punya Alvin"}`).want(t, 201, ""))
	theirs := parse(sultan.mutate("POST", path+"/comments", `{"body":"Punya Sultan"}`).want(t, 201, ""))
	if mine.EditedAt != nil || !mine.CanEdit || !mine.CanDelete {
		t.Fatalf("%+v", mine)
	}
	if seen := list(sultan); len(seen) != 2 || seen[1].CanEdit || !seen[1].CanDelete {
		t.Fatalf("Supervisor: %+v", seen)
	}
	if seen := list(alvin); seen[0].CanEdit || seen[0].CanDelete {
		t.Fatalf("Staff: %+v", seen)
	}
	url := path + "/comments/" + mine.ID
	alvin.mutate("PATCH", url, `{"body":" "}`).want(t, 422, "VALIDATION_FAILED")
	if got := parse(alvin.mutate("PATCH", url, `{"body":"Diperbaiki"}`).want(t, 200, "")); got.Body != "Diperbaiki" || got.EditedAt == nil {
		t.Fatalf("%+v", got)
	}
	sultan.mutate("PATCH", url, `{"body":"Palsu"}`).want(t, 403, "FORBIDDEN")
	alvin.mutate("DELETE", path+"/comments/"+theirs.ID, "").want(t, 403, "FORBIDDEN")
	// Komentar tugas lain tidak dapat disentuh lewat tugas ini.
	other := alvin.newTask(alvinID, "")
	alvin.mutate("DELETE", "/tasks/"+other.ID+"/comments/"+mine.ID, "").want(t, 404, "NOT_FOUND")
	key := uuid.New().String()
	for range 2 {
		sultan.do("DELETE", url, "", "Idempotency-Key", key).want(t, 204, "")
	}
	alvin.mutate("PATCH", url, `{"body":"x"}`).want(t, 404, "NOT_FOUND")
	if seen := list(alvin); len(seen) != 1 || seen[0].ID != theirs.ID {
		t.Fatalf("%+v", seen)
	}
	if n := count(t, h, "task_comments WHERE body = '' AND deleted_by IS NOT NULL"); n != "1" {
		t.Fatal("isi komentar terhapus masih tersimpan")
	}
	if n := count(t, h, "task_activity_logs WHERE action IN ('comment.update', 'comment.delete') AND before_data IS NULL AND after_data IS NULL"); n != "2" {
		t.Fatal(n)
	}
	now := alvin.do("GET", path, "").want(t, 200, "").task(t)
	if now.Version != 1 || now.Revision != 1 {
		t.Fatalf("%+v", now)
	}
	alvin.act(now, "archive", because).want(t, 200, "")
	sultan.mutate("PATCH", path+"/comments/"+theirs.ID, `{"body":"x"}`).want(t, 409, "TASK_ARCHIVED")
	sultan.mutate("DELETE", path+"/comments/"+theirs.ID, "").want(t, 409, "TASK_ARCHIVED")
	if seen := list(sultan); seen[0].CanEdit || seen[0].CanDelete {
		t.Fatalf("arsip: %+v", seen)
	}
}
