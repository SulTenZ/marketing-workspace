package app

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"unggulmart/marketing-workspace/apps/api/internal/testutil"
)

func (c *client) working(assignee, kind string) taskReply {
	c.h.t.Helper()
	task := c.newTask(assignee, `,"kind":"`+kind+`"`)
	if kind != "other" { // Isi file diuji di files_integration_test.go.
		testutil.Exec(c.h.t, c.h.owner, `
			INSERT INTO task_files (id, task_id, uploaded_by, name, media_type, size, drive_id, status, ready_at)
			VALUES (gen_random_uuid(), $1, $2, 'uji', 'image/png', 1, gen_random_uuid()::text, 'ready', now())`, task.ID, assignee)
	}
	return c.act(task, "start", "").want(c.h.t, 200, "").task(c.h.t)
}

func (c *client) ask(task taskReply, reviewer string) reply {
	c.h.t.Helper()
	return c.act(task, "request-review", `,"reviewer_id":"`+reviewer+`"`)
}

// decide menjalankan approve, request-changes, atau cancel pada putaran terbaru.
func (c *client) decide(task taskReply, action, extra string) reply {
	c.h.t.Helper()
	return c.act(task, "reviews/"+task.Reviews[0].ID+"/"+action, extra)
}

const note = `,"note":"Logonya kekecilan"`

func TestStaffContentNeedsSupervisor(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	alvin, alvinID := signedIn(h, "alvin", "staff")
	sultan, sultanID := signedIn(h, "sultan", "supervisor")
	other, otherID := signedIn(h, "lain", "staff")
	for _, kind := range []string{"content", "flyer"} {
		task := alvin.working(alvinID, kind)
		if !task.RequiresReview || task.Kind != kind || slices.Contains(task.Actions, "complete") {
			t.Fatalf("%+v", task)
		}
		alvin.act(task, "complete", "").want(t, 409, "REVIEW_REQUIRED")
		inactive := h.user("mati"+kind, "supervisor", false)
		testutil.Exec(t, h.owner, `UPDATE users SET is_active = false WHERE id = $1`, inactive)
		for _, bad := range []string{otherID, alvinID, inactive, "x"} {
			if out := alvin.ask(task, bad).want(t, 422, "VALIDATION_FAILED"); out.Error.Fields["reviewer_id"] == "" {
				t.Fatal(out.body)
			}
		}
		sultan.ask(task, sultanID).want(t, 403, "FORBIDDEN")
		task = alvin.ask(task, sultanID).want(t, 200, "").task(t)
		if task.Status != "review" || len(task.Reviews) != 1 || task.Reviews[0].Status != "pending" || task.Reviewer.ID != sultanID {
			t.Fatalf("%+v", task)
		}
		alvin.decide(task, "approve", "").want(t, 403, "SELF_APPROVAL_FORBIDDEN")
		other.decide(task, "approve", "").want(t, 403, "FORBIDDEN")
		if out := sultan.do("GET", "/tasks?reviewing=true", "").want(t, 200, ""); !strings.Contains(out.body, task.ID) {
			t.Fatal(out.body)
		}
		if out := alvin.do("GET", "/tasks?reviewing=true", "").want(t, 200, ""); strings.Contains(out.body, task.ID) {
			t.Fatal(out.body)
		}
		task = sultan.decide(task, "approve", "").want(t, 200, "").task(t)
		if task.Status != "done" || *task.Method != "review-approved" || task.CompletedBy.ID != sultanID || task.Reviews[0].Status != "approved" {
			t.Fatalf("%+v", task)
		}
	}
	for event, user := range map[string]string{"review_requested": sultanID, "task_approved": alvinID} {
		if n := count(t, h, "notifications WHERE type = '"+event+"' AND user_id = '"+user+"' AND review_id IS NOT NULL"); n != "2" {
			t.Fatal(event, n)
		}
	}
	if out := sultan.do("GET", "/tasks?scope=team&kind=flyer", "").want(t, 200, ""); strings.Count(out.body, `"kind":"flyer"`) != 1 || strings.Contains(out.body, `"kind":"content"`) {
		t.Fatal(out.body)
	}
	sultan.do("GET", "/tasks?kind=x", "").want(t, 400, "INVALID_QUERY")
	alvin.mutate("POST", "/tasks", `{"title":"x","kind":"reels"}`).want(t, 422, "VALIDATION_FAILED")
}

func TestVoluntaryReview(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	alvin, alvinID := signedIn(h, "alvin", "staff")
	sultan, sultanID := signedIn(h, "sultan", "supervisor")
	sultan.act(sultan.working(sultanID, "content"), "complete", "").want(t, 200, "")
	alvin.act(alvin.working(alvinID, "document"), "complete", "").want(t, 200, "")
	alvin.act(alvin.working(alvinID, "other"), "complete", "").want(t, 200, "")

	task := sultan.ask(sultan.working(sultanID, "content"), alvinID).want(t, 200, "").task(t)
	sultan.act(task, "complete", "").want(t, 409, "INVALID_TRANSITION")
	sultan.decide(task, "approve", "").want(t, 403, "SELF_APPROVAL_FORBIDDEN")
	if task = alvin.decide(task, "approve", "").want(t, 200, "").task(t); task.CompletedBy.ID != alvinID {
		t.Fatalf("%+v", task)
	}
}

func TestRevisionRounds(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	alvin, alvinID := signedIn(h, "alvin", "staff")
	sultan, sultanID := signedIn(h, "sultan", "supervisor")
	task := alvin.working(alvinID, "content")
	item := alvin.act(task, "checklist", `,"label":"Caption"`).want(t, 201, "").task(t)
	alvin.ask(item, sultanID).want(t, 409, "CHECKLIST_INCOMPLETE")
	task = alvin.mutate("PATCH", "/tasks/"+task.ID+"/checklist/"+item.Items[0].ID, fmt.Sprintf(`{"expected_version":%d,"is_checked":true}`, item.Version)).want(t, 200, "").task(t)
	first := alvin.ask(task, sultanID).want(t, 200, "").task(t)
	for _, empty := range []string{"", `,"note":" "`} {
		sultan.decide(first, "request-changes", empty).want(t, 422, "VALIDATION_FAILED")
	}
	task = sultan.decide(first, "request-changes", note).want(t, 200, "").task(t)
	if task.Status != "in_progress" || task.CompletedBy != nil || *task.Reviews[0].Note != "Logonya kekecilan" {
		t.Fatalf("%+v", task)
	}
	task = alvin.ask(task, sultanID).want(t, 200, "").task(t)
	if len(task.Reviews) != 2 || task.Reviews[0].Round != 2 || task.Reviews[1].Status != "changes_requested" {
		t.Fatalf("%+v", task.Reviews)
	}
	// Keputusan dari notifikasi putaran lama ditolak walau versinya terkini.
	stale := task
	stale.Reviews = task.Reviews[1:]
	sultan.decide(stale, "approve", "").want(t, 409, "VERSION_CONFLICT")
	stale.Reviews[0].ID = task.ID
	sultan.decide(stale, "approve", "").want(t, 404, "NOT_FOUND")
	sultan.decide(sultan.do("GET", "/tasks/"+task.ID, "").task(t), "approve", "").want(t, 200, "")
	if n := count(t, h, "notifications WHERE type = 'changes_requested' AND user_id = '"+alvinID+"'"); n != "1" {
		t.Fatal(n)
	}
}

func TestReviewFreezesContent(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	alvin, alvinID := signedIn(h, "alvin", "staff")
	_, sultanID := signedIn(h, "sultan", "supervisor")
	task := alvin.ask(alvin.working(alvinID, "content"), sultanID).want(t, 200, "").task(t)
	alvin.mutate("PATCH", "/tasks/"+task.ID, fmt.Sprintf(`{"expected_version":%d,"title":"x"}`, task.Version)).want(t, 409, "INVALID_TRANSITION")
	alvin.act(task, "checklist", `,"label":"x"`).want(t, 409, "INVALID_TRANSITION")
	alvin.act(task, "archive", because).want(t, 409, "INVALID_TRANSITION")
	alvin.act(task, "return-to-todo", because).want(t, 409, "INVALID_TRANSITION")
	alvin.mutate("POST", "/tasks/"+task.ID+"/comments", `{"body":"Mohon dicek"}`).want(t, 201, "")
}

func TestCancelAndReopen(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	alvin, alvinID := signedIn(h, "alvin", "staff")
	sultan, sultanID := signedIn(h, "sultan", "supervisor")
	other, _ := signedIn(h, "lain", "staff")
	task := alvin.ask(alvin.working(alvinID, "content"), sultanID).want(t, 200, "").task(t)
	other.decide(task, "cancel", because).want(t, 403, "FORBIDDEN")
	alvin.decide(task, "cancel", "").want(t, 422, "VALIDATION_FAILED")
	task = alvin.decide(task, "cancel", because).want(t, 200, "").task(t)
	if task.Status != "in_progress" || task.Reviews[0].Status != "cancelled" {
		t.Fatalf("%+v", task)
	}
	task = alvin.ask(task, sultanID).want(t, 200, "").task(t)
	task = sultan.decide(task, "approve", "").want(t, 200, "").task(t)
	alvin.mutate("PATCH", "/tasks/"+task.ID, fmt.Sprintf(`{"expected_version":%d,"title":"x"}`, task.Version)).want(t, 409, "REOPEN_REQUIRED")
	alvin.act(task, "reopen", "").want(t, 422, "VALIDATION_FAILED")
	other.act(task, "reopen", because).want(t, 403, "FORBIDDEN")
	task = alvin.act(task, "reopen", because).want(t, 200, "").task(t)
	if task.Status != "in_progress" || task.CompletedBy != nil || task.CompletedAt != nil || task.Method != nil || task.Reviews[0].Status != "approved" {
		t.Fatalf("%+v", task)
	}
	alvin.act(task, "complete", "").want(t, 409, "REVIEW_REQUIRED")
	if out := alvin.do("GET", "/tasks/"+task.ID+"/activity", "").want(t, 200, ""); !strings.Contains(out.body, `"completion_method": "review-approved"`) && !strings.Contains(out.body, `"completion_method":"review-approved"`) {
		t.Fatal("penyelesaian lama hilang dari riwayat")
	}
}

func TestKindCannotDodgeReview(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	alvin, alvinID := signedIn(h, "alvin", "staff")
	sultan, _ := signedIn(h, "sultan", "supervisor")
	task := alvin.newTask(alvinID, `,"kind":"content"`)
	change := func(c *client, version int64, kind, extra string) reply {
		return c.mutate("PATCH", "/tasks/"+task.ID, fmt.Sprintf(`{"expected_version":%d,"kind":"%s"%s}`, version, kind, extra))
	}
	change(alvin, 1, "other", "").want(t, 403, "FORBIDDEN")
	change(sultan, 1, "document", `,"admin_override_reason":"Salah pilih"`).want(t, 200, "")
	if got := change(alvin, 2, "flyer", "").want(t, 200, "").task(t); !got.RequiresReview {
		t.Fatalf("%+v", got)
	}
}

func TestReassignRecalculatesReview(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	alvin, alvinID := signedIn(h, "alvin", "staff")
	sultan, sultanID := signedIn(h, "sultan", "supervisor")
	move := func(c *client, task taskReply, to string) taskReply {
		return c.mutate("PATCH", "/tasks/"+task.ID, fmt.Sprintf(`{"expected_version":%d,"assignee_id":"%s"}`, task.Version, to)).want(t, 200, "").task(t)
	}
	task := alvin.ask(alvin.working(alvinID, "content"), sultanID).want(t, 200, "").task(t)
	task = sultan.decide(task, "request-changes", note).want(t, 200, "").task(t)
	// Reviewer lama mengambil alih tugas: ia tidak lagi menjadi reviewernya.
	task = move(alvin, task, sultanID)
	if task.RequiresReview || task.Reviewer != nil {
		t.Fatalf("%+v", task)
	}
	sultan.act(task, "complete", "").want(t, 200, "")
	alvin.act(move(sultan, sultan.working(sultanID, "flyer"), alvinID), "complete", "").want(t, 409, "REVIEW_REQUIRED")
}

func TestDemotedReviewer(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	admin, _ := signedIn(h, "admin", "supervisor")
	alvin, alvinID := signedIn(h, "alvin", "staff")
	sultan, sultanID := signedIn(h, "sultan", "supervisor")
	task := alvin.ask(alvin.working(alvinID, "content"), sultanID).want(t, 200, "").task(t)
	if out := admin.mutate("PATCH", "/admin/users/"+sultanID, `{"expected_version":1,"is_active":false}`).want(t, 409, "ACTIVE_RESPONSIBILITIES"); !strings.Contains(out.Error.Fields["is_active"], "TASK-1") {
		t.Fatal(out.body)
	}
	admin.mutate("PATCH", "/admin/users/"+sultanID, `{"expected_version":1,"role":"staff"}`).want(t, 200, "")
	sultan.login("sultan", testPassword).want(t, 200, "")
	sultan.decide(task, "approve", "").want(t, 403, "FORBIDDEN")
	alvin.decide(task, "cancel", because).want(t, 200, "")
	admin.mutate("PATCH", "/admin/users/"+sultanID, `{"expected_version":2,"is_active":false}`).want(t, 200, "")
}

func TestApproveCancelRace(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	alvin, alvinID := signedIn(h, "alvin", "staff")
	sultan, sultanID := signedIn(h, "sultan", "supervisor")
	for range 10 {
		task := alvin.ask(alvin.working(alvinID, "content"), sultanID).want(t, 200, "").task(t)
		var wg sync.WaitGroup
		var approved, cancelled reply
		wg.Go(func() { approved = sultan.decide(task, "approve", "") })
		wg.Go(func() { cancelled = alvin.decide(task, "cancel", because) })
		wg.Wait()
		if (approved.status == 200) == (cancelled.status == 200) {
			t.Fatalf("approve %s, cancel %s", approved.body, cancelled.body)
		}
	}
	if count(t, h, "task_reviews WHERE status = 'pending'") != "0" ||
		count(t, h, "notifications WHERE type = 'task_approved'") != count(t, h, "tasks WHERE status = 'done'") {
		t.Fatal("keputusan ganda")
	}
}

func TestDeactivationRacesReviewRequest(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	admin, _ := signedIn(h, "admin", "supervisor")
	alvin, alvinID := signedIn(h, "alvin", "staff")
	for i := range 6 {
		id := h.user(fmt.Sprintf("cek%d", i), "supervisor", false)
		task := alvin.working(alvinID, "content")
		var wg sync.WaitGroup
		var asked, off reply
		wg.Go(func() { asked = alvin.ask(task, id) })
		wg.Go(func() { off = admin.mutate("PATCH", "/admin/users/"+id, `{"expected_version":1,"is_active":false}`) })
		wg.Wait()
		if (asked.status == 200) == (off.status == 200) {
			t.Fatalf("review %s, nonaktif %s", asked.body, off.body)
		}
	}
}
