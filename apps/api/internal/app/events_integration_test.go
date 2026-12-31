package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"uuid"

	"unggulmart/marketing-workspace/apps/api/internal/testutil"
)

type eventReply struct {
	ID, Title, Description, Category, Scale, Location string
	Version                                           int64
	Pic                                               struct{ ID string }
	IsAllDay                                          bool    `json:"is_all_day"`
	StartDate                                         *string `json:"start_date"`
	EndDate                                           *string `json:"end_date"`
	StartsAt                                          *string `json:"starts_at"`
	EndsAt                                            *string `json:"ends_at"`
	ArchivedAt                                        *string `json:"archived_at"`
	Progress                                          struct{ Done, Total int }
	Actions                                           []string `json:"allowed_actions"`
	NeedsReason                                       bool     `json:"needs_override_reason"`
}

func decode[T any](t *testing.T, r reply) (out T) {
	t.Helper()
	if err := json.Unmarshal(r.Data, &out); err != nil {
		t.Fatal(err, r.body)
	}
	return out
}

func allDay(start, end string) string {
	return fmt.Sprintf(`"is_all_day":true,"start_date":"%s","end_date":"%s"`, start, end)
}

// wita menghasilkan tanggal WITA relatif terhadap hari ini.
func (h *harness) wita(days int) string {
	h.t.Helper()
	return testutil.Scalar(h.t, h.owner, fmt.Sprintf(`SELECT ((now() AT TIME ZONE 'Asia/Makassar')::date + %d)::text`, days))
}

func (c *client) newEvent(pic, schedule string) eventReply {
	c.h.t.Helper()
	body := fmt.Sprintf(`{"title":"Pameran","category":"promo","scale":"large","pic_id":"%s",%s}`, pic, schedule)
	return decode[eventReply](c.h.t, c.mutate("POST", "/events", body).want(c.h.t, 201, ""))
}

func (c *client) patchEvent(event eventReply, fields string) reply {
	c.h.t.Helper()
	return c.mutate("PATCH", "/events/"+event.ID, fmt.Sprintf(`{"expected_version":%d,%s}`, event.Version, fields))
}

func (c *client) eventAct(event eventReply, action string) reply {
	c.h.t.Helper()
	return c.mutate("POST", "/events/"+event.ID+"/"+action, fmt.Sprintf(`{"expected_version":%d%s}`, event.Version, because))
}

func TestEventLifecycle(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	alvin, alvinID := signedIn(h, "alvin", "staff")

	// PIC default adalah pembuat; akhir seharian eksklusif.
	event := decode[eventReply](t, alvin.mutate("POST", "/events",
		`{"title":"Bazar","category":"event","scale":"small","location":"Lapangan","description":"Rincian",`+allDay("2026-11-07", "2026-11-08")+`}`).want(t, 201, ""))
	if event.Pic.ID != alvinID || event.Version != 1 || !event.IsAllDay || *event.StartDate != "2026-11-07" || *event.EndDate != "2026-11-08" ||
		event.StartsAt != nil || event.Location != "Lapangan" || event.Progress.Total != 0 || !slices.Equal(event.Actions, []string{"edit", "archive"}) {
		t.Fatalf("%+v", event)
	}

	// Mengganti bentuk jadwal; waktu berjam disimpan sebagai instant.
	timed := decode[eventReply](t, alvin.patchEvent(event,
		`"is_all_day":false,"start_date":null,"end_date":null,"starts_at":"2026-11-07T08:00:00+08:00","ends_at":"2026-11-07T10:00:00+08:00"`).want(t, 200, ""))
	if timed.IsAllDay || timed.StartDate != nil || *timed.StartsAt != "2026-11-07T00:00:00Z" || *timed.EndsAt != "2026-11-07T02:00:00Z" || timed.Version != 2 {
		t.Fatalf("%+v", timed)
	}
	alvin.patchEvent(event, `"title":"Basi"`).want(t, 409, "VERSION_CONFLICT")
	if same := decode[eventReply](t, alvin.patchEvent(timed, `"title":"Bazar"`).want(t, 200, "")); same.Version != 2 {
		t.Fatal("perubahan kosong menaikkan versi", same.Version)
	}

	alvin.eventAct(timed, "restore").want(t, 409, "INVALID_TRANSITION")
	alvin.mutate("POST", "/events/"+event.ID+"/archive", `{"expected_version":2,"reason":" "}`).want(t, 422, "VALIDATION_FAILED")
	archived := decode[eventReply](t, alvin.eventAct(timed, "archive").want(t, 200, ""))
	if archived.ArchivedAt == nil || !slices.Equal(archived.Actions, []string{"restore"}) {
		t.Fatalf("%+v", archived)
	}
	alvin.patchEvent(archived, `"title":"x"`).want(t, 409, "EVENT_ARCHIVED")
	restored := decode[eventReply](t, alvin.eventAct(archived, "restore").want(t, 200, ""))
	if restored.ArchivedAt != nil || restored.Version != 4 {
		t.Fatalf("%+v", restored)
	}

	history := decode[[]struct {
		Action string
		Reason *string
		Before map[string]any `json:"before_data"`
		After  map[string]any `json:"after_data"`
	}](t, alvin.do("GET", "/events/"+event.ID+"/activity", "").want(t, 200, ""))
	if len(history) != 4 || history[0].Action != "event.restore" || *history[0].Reason != "Alasan uji" ||
		history[2].Before["is_all_day"] != true || history[2].After["is_all_day"] != false || history[3].Action != "event.create" {
		t.Fatalf("%+v", history)
	}
	alvin.do("GET", "/events/"+uuid.New().String(), "").want(t, 404, "NOT_FOUND")
	alvin.do("GET", "/events/"+uuid.New().String()+"/activity", "").want(t, 404, "NOT_FOUND")
	alvin.do("GET", "/events/"+uuid.New().String()+"/tasks", "").want(t, 404, "NOT_FOUND")
}

func TestEventValidation(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	c, _ := signedIn(h, "alvin", "staff")
	day := allDay("2026-11-07", "2026-11-08")
	for _, test := range [][2]string{
		{`{"title":" ","category":"event","scale":"small",` + day + `}`, "title"},
		{`{"title":"` + strings.Repeat("a", 161) + `","category":"event","scale":"small",` + day + `}`, "title"},
		{`{"title":"x","category":"task","scale":"small",` + day + `}`, "category"},
		{`{"title":"x","category":"event","scale":"huge",` + day + `}`, "scale"},
		{`{"title":"x","category":"event","scale":"small","location":"` + strings.Repeat("a", 501) + `",` + day + `}`, "location"},
		{`{"title":"x","category":"event","scale":"small","pic_id":"` + uuid.New().String() + `",` + day + `}`, "pic_id"},
		{`{"title":"x","category":"event","scale":"small",` + allDay("2026-11-07", "2026-11-07") + `}`, "end_date"},
		{`{"title":"x","category":"event","scale":"small",` + allDay("2026-02-30", "2026-03-02") + `}`, "start_date"},
		{`{"title":"x","category":"event","scale":"small","is_all_day":true}`, "start_date"},
		{`{"title":"x","category":"event","scale":"small","is_all_day":false}`, "starts_at"},
		{`{"title":"x","category":"event","scale":"small","is_all_day":false,"starts_at":"2026-11-07T08:00:00+08:00","ends_at":"2026-11-07T08:00:00+08:00"}`, "ends_at"},
		{`{"title":"x","category":"event","scale":"small","starts_at":"2026-11-07T08:00:00+08:00",` + day + `}`, "starts_at"},
	} {
		if out := c.mutate("POST", "/events", test[0]).want(t, 422, "VALIDATION_FAILED"); out.Error.Fields[test[1]] == "" {
			t.Errorf("%s: %s", test[1], out.body)
		}
	}
	c.mutate("POST", "/events", `{"title":"x","version":9}`).want(t, 400, "INVALID_JSON")
	if n := count(t, h, "calendar_events"); n != "0" {
		t.Fatal(n)
	}
}

func TestEventPermissionsAndReplay(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	sultan, sultanID := signedIn(h, "sultan", "supervisor")
	alvin, alvinID := signedIn(h, "alvin", "staff")
	budi, _ := signedIn(h, "budi", "staff")
	event := sultan.newEvent(sultanID, allDay("2026-11-07", "2026-11-08"))

	seen := decode[eventReply](t, alvin.do("GET", "/events/"+event.ID, "").want(t, 200, ""))
	if len(seen.Actions) != 0 || seen.NeedsReason {
		t.Fatalf("%+v", seen)
	}
	alvin.patchEvent(event, `"title":"x"`).want(t, 403, "FORBIDDEN")
	alvin.eventAct(event, "archive").want(t, 403, "FORBIDDEN")

	// PIC boleh mengubah; Supervisor di luar event wajib beralasan.
	mine := alvin.newEvent(alvinID, allDay("2026-11-07", "2026-11-08"))
	budi.patchEvent(mine, `"title":"x"`).want(t, 403, "FORBIDDEN")
	if out := sultan.patchEvent(mine, `"title":"x"`).want(t, 422, "VALIDATION_FAILED"); out.Error.Fields["admin_override_reason"] == "" {
		t.Fatal(out.body)
	}
	sultan.patchEvent(mine, `"title":"x","admin_override_reason":"Koreksi"`).want(t, 200, "")
	if got := testutil.Scalar(t, h.owner, `SELECT reason || (after_data->>'admin_override') FROM audit_logs WHERE action = 'event.update'`); got != "Koreksitrue" {
		t.Fatal(got)
	}

	// Key sama tidak membuat event kedua; key sama untuk isi lain ditolak.
	key := uuid.New().String()
	body := `{"title":"Sekali","category":"event","scale":"small",` + allDay("2026-11-07", "2026-11-08") + `}`
	first := decode[eventReply](t, alvin.do("POST", "/events", body, "Idempotency-Key", key).want(t, 201, ""))
	again := decode[eventReply](t, alvin.do("POST", "/events", body, "Idempotency-Key", key).want(t, 201, ""))
	if first.ID != again.ID {
		t.Fatal("replay membuat event baru")
	}
	alvin.do("POST", "/events", strings.Replace(body, "Sekali", "Lain", 1), "Idempotency-Key", key).want(t, 409, "IDEMPOTENCY_CONFLICT")

	// Riwayat event tidak bercampur dengan audit administrasi.
	if out := sultan.do("GET", "/admin/audit", "").want(t, 200, ""); strings.Contains(out.body, "event.create") {
		t.Fatal(out.body)
	}
}

func TestLinkedTasksAndProgress(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	alvin, alvinID := signedIn(h, "alvin", "staff")
	event := alvin.newEvent(alvinID, allDay("2026-11-07", "2026-11-08"))
	link := `,"event_id":"` + event.ID + `"`
	done, open, archived := alvin.newTask(alvinID, link), alvin.newTask(alvinID, link), alvin.newTask(alvinID, link)
	done = alvin.act(done, "start", "").want(t, 200, "").task(t)
	alvin.act(done, "complete", "").want(t, 200, "")
	alvin.act(archived, "archive", because).want(t, 200, "")
	alvin.newTask(alvinID, "")

	event = decode[eventReply](t, alvin.do("GET", "/events/"+event.ID, "").want(t, 200, ""))
	if event.Progress.Done != 1 || event.Progress.Total != 2 {
		t.Fatalf("%+v", event.Progress)
	}
	linked := decode[[]taskReply](t, alvin.do("GET", "/events/"+event.ID+"/tasks?limit=1", "").want(t, 200, ""))
	if len(linked) != 1 || linked[0].ID != open.ID {
		t.Fatalf("%+v", linked)
	}
	if got := decode[[]taskReply](t, alvin.do("GET", "/tasks?scope=team&event_id="+event.ID, "").want(t, 200, "")); len(got) != 2 {
		t.Fatalf("%+v", got)
	}

	// Arsip event tidak menyentuh tugasnya, dan tugas menampilkan labelnya.
	alvin.eventAct(event, "archive").want(t, 200, "")
	type ref struct {
		Event *struct {
			ID, Title string
			Archived  bool `json:"is_archived"`
		}
		Version  int64
		Revision int64   `json:"content_revision"`
		Archived *string `json:"archived_at"`
	}
	task := decode[ref](t, alvin.do("GET", "/tasks/"+open.ID, "").want(t, 200, ""))
	if task.Event == nil || task.Event.Title != "Pameran" || !task.Event.Archived || task.Archived != nil || task.Version != 1 {
		t.Fatalf("%+v", task)
	}
	// Tugas yang sudah terhubung tetap dapat diubah, tetapi hubungan baru ke arsip ditolak.
	alvin.mutate("PATCH", "/tasks/"+open.ID, `{"expected_version":1,"title":"Baru","event_id":"`+event.ID+`"}`).want(t, 200, "")
	out := alvin.mutate("POST", "/tasks", `{"title":"x"`+link+`}`).want(t, 422, "VALIDATION_FAILED")
	if out.Error.Fields["event_id"] == "" {
		t.Fatal(out.body)
	}
	alvin.mutate("POST", "/tasks", `{"title":"x","event_id":"`+uuid.New().String()+`"}`).want(t, 422, "VALIDATION_FAILED")
	alvin.mutate("POST", "/tasks", `{"title":"x","event_id":"bukan-uuid"}`).want(t, 422, "VALIDATION_FAILED")
	// Melepas event adalah perubahan substantif.
	free := decode[ref](t, alvin.mutate("PATCH", "/tasks/"+open.ID, `{"expected_version":2,"event_id":null}`).want(t, 200, ""))
	if free.Event != nil || free.Revision != 3 {
		t.Fatalf("%+v", free)
	}
}

func TestDeactivationGuardsEvents(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	admin, adminID := signedIn(h, "admin", "supervisor")
	_, alvinID := signedIn(h, "alvin", "staff")
	off := func() reply {
		return admin.mutate("PATCH", "/admin/users/"+alvinID, `{"expected_version":1,"is_active":false}`)
	}
	// Berlangsung hari ini, mendatang, dan yang sudah lewat.
	today := admin.newEvent(alvinID, allDay(h.wita(-1), h.wita(1)))
	future := admin.newEvent(alvinID, `"is_all_day":false,"starts_at":"2999-01-01T08:00:00+08:00","ends_at":"2999-01-01T09:00:00+08:00"`)
	past := admin.newEvent(alvinID, allDay(h.wita(-2), h.wita(0)))
	if out := off().want(t, 409, "ACTIVE_RESPONSIBILITIES"); !strings.Contains(out.Error.Fields["is_active"], "2 event") {
		t.Fatal(out.body)
	}
	admin.patchEvent(today, `"pic_id":"`+adminID+`"`).want(t, 200, "")
	future = decode[eventReply](t, admin.eventAct(future, "archive").want(t, 200, ""))
	off().want(t, 200, "")

	// Event tidak boleh kembali menjadi tanggung jawab akun nonaktif.
	admin.eventAct(future, "restore").want(t, 409, "ASSIGNEE_INACTIVE")
	admin.patchEvent(past, allDay(h.wita(1), h.wita(2))).want(t, 422, "VALIDATION_FAILED")
	admin.patchEvent(past, `"title":"Catatan lama"`).want(t, 200, "")

	for i := range 6 {
		id := h.user(fmt.Sprintf("balap%d", i), "staff", false)
		var wg sync.WaitGroup
		var created, deactivated reply
		wg.Go(func() {
			created = admin.mutate("POST", "/events", `{"title":"Balap","category":"event","scale":"small","pic_id":"`+id+`",`+allDay("2999-01-01", "2999-01-02")+`}`)
		})
		wg.Go(func() {
			deactivated = admin.mutate("PATCH", "/admin/users/"+id, `{"expected_version":1,"is_active":false}`)
		})
		wg.Wait()
		if (created.status == 201) == (deactivated.status == 200) {
			t.Fatalf("event %d, deaktivasi %d", created.status, deactivated.status)
		}
	}
}

func TestEventList(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	alvin, alvinID := signedIn(h, "alvin", "staff")
	_, budiID := signedIn(h, "budi", "staff")
	first := alvin.newEvent(alvinID, allDay("2026-11-01", "2026-11-03"))
	second := alvin.newEvent(budiID, allDay("2026-11-03", "2026-11-04"))
	gone := alvin.newEvent(alvinID, allDay("2026-11-01", "2026-11-02"))
	alvin.eventAct(gone, "archive").want(t, 200, "")
	for query, want := range map[string][]string{
		"":                                 {second.ID, first.ID},
		"?start=2026-11-03":                {second.ID},
		"?end=2026-11-03":                  {first.ID},
		"?pic_id=" + budiID:                {second.ID},
		"?archived=true":                   {gone.ID},
		"?limit=1":                         {second.ID},
		"?start=2026-12-01&end=2026-12-31": {},
	} {
		got := []string{}
		for _, event := range decode[[]eventReply](t, alvin.do("GET", "/events"+query, "").want(t, 200, "")) {
			got = append(got, event.ID)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %v, ingin %v", query, got, want)
		}
	}
	for _, query := range []string{"?start=besok", "?pic_id=x", "?archived=ya"} {
		alvin.do("GET", "/events"+query, "").want(t, 400, "INVALID_QUERY")
	}
}

func TestUpcomingEvents(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	alvin, alvinID := signedIn(h, "alvin", "staff")
	later := alvin.newEvent(alvinID, allDay(h.wita(29), h.wita(31)))
	ongoing := alvin.newEvent(alvinID, allDay(h.wita(-3), h.wita(1)))
	alvin.newEvent(alvinID, allDay(h.wita(-3), h.wita(0)))
	alvin.newEvent(alvinID, allDay(h.wita(31), h.wita(32)))
	alvin.eventAct(alvin.newEvent(alvinID, allDay(h.wita(1), h.wita(2))), "archive").want(t, 200, "")
	got := decode[struct {
		Events []struct {
			ID      string
			Ongoing bool `json:"is_ongoing"`
		}
	}](t, alvin.do("GET", "/dashboard", "").want(t, 200, "")).Events
	if len(got) != 2 || got[0].ID != ongoing.ID || !got[0].Ongoing || got[1].ID != later.ID || got[1].Ongoing {
		t.Fatalf("%+v", got)
	}
}

type calendarReply struct {
	Items []struct {
		ID, Title, Category, URL string
		SourceType               string `json:"source_type"`
		SourceID                 string `json:"source_id"`
		Start                    string
		End                      *string
		AllDay                   bool `json:"all_day"`
		Pic                      struct{ ID string }
		Status                   *string
		IsOverdue                bool `json:"is_overdue"`
	}
	Hijri []struct {
		Gregorian  string `json:"gregorian_date"`
		Day        int    `json:"hijri_day"`
		Month      int    `json:"hijri_month"`
		Year       int    `json:"hijri_year"`
		Source     string
		Version    string `json:"source_version"`
		IsEstimate bool   `json:"is_estimate"`
	} `json:"hijri_dates"`
}

func (c *client) calendar(query string) calendarReply {
	c.h.t.Helper()
	return decode[calendarReply](c.h.t, c.do("GET", "/calendar?"+query, "").want(c.h.t, 200, ""))
}

func TestCalendarProjection(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	alvin, alvinID := signedIn(h, "alvin", "staff")
	_, budiID := signedIn(h, "budi", "staff")
	timed := func(start, end string) string {
		return fmt.Sprintf(`"is_all_day":false,"starts_at":"%s","ends_at":"%s"`, start, end)
	}
	titled := func(event eventReply, title string) {
		alvin.patchEvent(event, `"title":"`+title+`"`).want(t, 200, "")
	}
	// November 2026 di WITA berarti [1 Nov 00.00, 1 Des 00.00) +08:00.
	titled(alvin.newEvent(alvinID, allDay("2026-10-30", "2026-11-01")), "habis sebelum")
	titled(alvin.newEvent(alvinID, allDay("2026-10-30", "2026-11-02")), "menyeberang")
	titled(alvin.newEvent(budiID, timed("2026-10-31T23:00:00+08:00", "2026-11-01T00:00:00+08:00")), "tepat berakhir")
	titled(alvin.newEvent(budiID, timed("2026-11-30T23:30:00+08:00", "2026-12-01T01:00:00+08:00")), "malam terakhir")
	titled(alvin.newEvent(budiID, timed("2026-12-01T00:00:00+08:00", "2026-12-01T01:00:00+08:00")), "bulan depan")
	gone := alvin.newEvent(alvinID, allDay("2026-11-05", "2026-11-06"))
	alvin.eventAct(gone, "archive").want(t, 200, "")

	date := alvin.newTask(alvinID, `,"due_date":"2026-11-30"`)
	clock := alvin.newTask(budiID, `,"due_at":"2026-11-01T00:00:00+08:00"`)
	alvin.newTask(alvinID, `,"due_at":"2026-12-01T00:00:00+08:00"`)
	alvin.newTask(alvinID, `,"due_date":"2026-12-01"`)
	alvin.newTask(alvinID, "")

	got := alvin.calendar("start=2026-11-01&end=2026-12-01")
	titles := []string{}
	for _, item := range got.Items {
		titles = append(titles, item.SourceType+":"+item.Title)
		if item.ID != item.SourceType+":"+item.SourceID {
			t.Errorf("ID proyeksi %s", item.ID)
		}
		switch item.SourceID {
		case date.ID:
			if !item.AllDay || item.Start != "2026-11-30" || *item.End != "2026-12-01" || item.Category != "task" || *item.Status != "todo" || item.URL != "/tasks/"+date.ID {
				t.Errorf("%+v", item)
			}
		case clock.ID:
			if item.AllDay || item.Start != "2026-10-31T16:00:00Z" || item.End != nil {
				t.Errorf("%+v", item)
			}
		}
		if item.SourceType == "event" && (item.Status != nil || item.URL != "/events/"+item.SourceID) {
			t.Errorf("%+v", item)
		}
	}
	slices.Sort(titles)
	if !slices.Equal(titles, []string{"event:malam terakhir", "event:menyeberang", "task:Uji", "task:Uji"}) {
		t.Fatal(titles)
	}
	if n := count(t, h, "calendar_events"); n != "6" {
		t.Fatal("deadline tugas membuat event", n)
	}

	// Mengubah tenggat memindahkan satu proyeksi yang sama; selesai tetap tampil, arsip tidak.
	alvin.mutate("PATCH", "/tasks/"+date.ID, `{"expected_version":1,"due_date":"2026-11-10"}`).want(t, 200, "")
	if got := alvin.calendar("start=2026-11-10&end=2026-11-11"); len(got.Items) != 1 || got.Items[0].ID != "task:"+date.ID {
		t.Fatalf("%+v", got.Items)
	}
	for query, want := range map[string]int{
		"&category=task": 2, "&category=promo": 2, "&category=meeting": 0, "&category=task&category=promo": 4,
		"&pic_id=" + budiID: 2, "&pic_id=" + alvinID + "&category=task": 1,
	} {
		if got := alvin.calendar("start=2026-11-01&end=2026-12-01" + query); len(got.Items) != want {
			t.Errorf("%s: %d item, ingin %d", query, len(got.Items), want)
		}
	}
	date = alvin.do("GET", "/tasks/"+date.ID, "").want(t, 200, "").task(t)
	date = alvin.act(date, "start", "").want(t, 200, "").task(t)
	date = alvin.act(date, "complete", "").want(t, 200, "").task(t)
	if got := alvin.calendar("start=2026-11-10&end=2026-11-11"); len(got.Items) != 1 || *got.Items[0].Status != "done" {
		t.Fatalf("%+v", got.Items)
	}
	alvin.act(date, "archive", because).want(t, 200, "")
	if got := alvin.calendar("start=2026-11-10&end=2026-11-11"); len(got.Items) != 0 {
		t.Fatalf("%+v", got.Items)
	}

	late := alvin.newTask(alvinID, `,"due_date":"`+h.wita(-1)+`"`)
	alvin.newTask(alvinID, `,"due_date":"`+h.wita(0)+`"`)
	for _, item := range alvin.calendar("category=task&start=" + h.wita(-1) + "&end=" + h.wita(1)).Items {
		if item.IsOverdue != (item.SourceID == late.ID) {
			t.Errorf("%+v", item)
		}
	}
}

func TestCalendarRangeAndHijri(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	alvin, _ := signedIn(h, "alvin", "staff")
	got := alvin.calendar("start=2027-02-07&end=2027-02-09").Hijri
	if len(got) != 2 || got[0].Gregorian != "2027-02-07" || got[0].Month != 8 || got[0].Day != 29 ||
		got[1].Month != 9 || got[1].Day != 1 || got[1].Year != 1448 || got[1].Source != "calculated" || got[1].Version == "" || !got[1].IsEstimate {
		t.Fatalf("%+v", got)
	}
	if got := alvin.calendar("start=2026-11-01&end=2027-02-02").Hijri; len(got) != 93 {
		t.Fatal(len(got))
	}
	for _, query := range []string{
		"", "start=2026-11-01", "start=2026-11-01&end=2026-11-01", "start=2026-11-01&end=2027-02-03", "start=x&end=2026-11-01",
		"start=2026-11-01&end=2026-11-02&category=libur", "start=2026-11-01&end=2026-11-02&pic_id=x",
	} {
		alvin.do("GET", "/calendar?"+query, "").want(t, 400, "INVALID_QUERY")
	}
	(&client{h: h}).do("GET", "/calendar?start=2026-11-01&end=2026-11-02", "").want(t, 401, "SESSION_INVALID")
}
