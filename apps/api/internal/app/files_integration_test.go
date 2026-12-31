package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"uuid"

	"unggulmart/marketing-workspace/apps/api/internal/drive"
	"unggulmart/marketing-workspace/apps/api/internal/drive/drivetest"
	"unggulmart/marketing-workspace/apps/api/internal/platform/db"
	"unggulmart/marketing-workspace/apps/api/internal/tasks"
	"unggulmart/marketing-workspace/apps/api/internal/testutil"
)

const (
	mp4 = "\x00\x00\x00\x20ftypisom"
	png = "\x89PNG\r\n\x1a\n"
)

type upload struct {
	ID    string `json:"file_id"`
	URL   string `json:"upload_url"`
	Media string `json:"media_type"`
}

func driveEnv(values map[string]string, address string) {
	cfg := drivetest.Config(address)
	values["DRIVE_CLIENT_ID"], values["DRIVE_CLIENT_SECRET"] = cfg.ClientID, cfg.ClientSecret
	values["DRIVE_REFRESH_TOKEN"], values["DRIVE_FOLDER_ID"], values["DRIVE_BASE_URL"] = cfg.RefreshToken, cfg.FolderID, address
}

func newFileHarness(t *testing.T) (*harness, *drivetest.Server) {
	t.Helper()
	fake := drivetest.New()
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	return newHarness(t, func(values map[string]string) { driveEnv(values, server.URL) }), fake
}

func (c *client) startFile(taskID, name string, size int) reply {
	c.h.t.Helper()
	body, _ := json.Marshal(map[string]any{"name": name, "size": size})
	return c.mutate("POST", "/tasks/"+taskID+"/files", string(body))
}

// send memulai unggahan dan mengirim isinya ke Drive tiruan seperti browser.
func (c *client) send(taskID, name, content string) (out upload) {
	c.h.t.Helper()
	started := c.startFile(taskID, name, len(content)).want(c.h.t, 201, "")
	if err := json.Unmarshal(started.Data, &out); err != nil {
		c.h.t.Fatal(err)
	}
	request, _ := http.NewRequest("PUT", out.URL, strings.NewReader(content))
	request.Header.Set("Content-Range", fmt.Sprintf("bytes 0-%d/%d", len(content)-1, len(content)))
	response, err := http.DefaultClient.Do(request)
	if err != nil || response.StatusCode != 200 {
		c.h.t.Fatal(err, response)
	}
	_ = response.Body.Close()
	return out
}

func (c *client) finish(taskID, fileID string) reply {
	c.h.t.Helper()
	return c.mutate("POST", "/tasks/"+taskID+"/files/"+fileID+"/finish", `{}`)
}

func (c *client) attach(taskID, name, content string) taskReply {
	c.h.t.Helper()
	return c.finish(taskID, c.send(taskID, name, content).ID).want(c.h.t, 200, "").task(c.h.t)
}

func (c *client) removeFile(task taskReply, fileID string, headers ...string) reply {
	c.h.t.Helper()
	return c.do("DELETE", "/tasks/"+task.ID+"/files/"+fileID, "", append([]string{"Idempotency-Key", uuid.New().String(), "If-Match", fmt.Sprintf(`"%d"`, task.Version)}, headers...)...)
}

func driveID(t *testing.T, h *harness, fileID string) string {
	t.Helper()
	return testutil.Scalar(t, h.owner, `SELECT drive_id FROM task_files WHERE id = '`+fileID+`'`)
}

func (h *harness) purge(server string, limit int) (int, error) {
	h.t.Helper()
	pool, err := db.OpenPool(h.t.Context(), h.url)
	if err != nil {
		h.t.Fatal(err)
	}
	defer pool.Close()
	return tasks.NewService(pool, nil, drive.New(drivetest.Config(server), http.DefaultClient), h.origin).PurgeFiles(h.t.Context(), limit)
}

func TestUploadLifecycle(t *testing.T) {
	t.Parallel()
	h, fake := newFileHarness(t)
	alvin, alvinID := signedIn(h, "alvin", "staff")
	reader, _ := signedIn(h, "lain", "staff")
	task := alvin.newTask(alvinID, `,"kind":"content"`)
	path := "/tasks/" + task.ID + "/files/"
	content := mp4 + strings.Repeat("0123456789", 1000)
	started := alvin.send(task.ID, "Promo 🎉 \"baru\".mp4", content)
	if started.Media != "video/mp4" {
		t.Fatalf("%+v", started)
	}
	if now := alvin.do("GET", "/tasks/"+task.ID, "").want(t, 200, "").task(t); len(now.Files) != 0 || now.Version != 1 {
		t.Fatalf("pending tampil: %+v", now)
	}
	alvin.do("GET", path+started.ID+"/content", "").want(t, 404, "NOT_FOUND")
	done := alvin.finish(task.ID, started.ID).want(t, 200, "").task(t)
	if len(done.Files) != 1 || done.Files[0].Name != "Promo 🎉 \"baru\".mp4" || done.Files[0].Size != int64(len(content)) || done.Files[0].RemovedAt != nil ||
		done.Version != 2 || done.Revision != task.Revision+1 {
		t.Fatalf("%+v", done)
	}
	if again := alvin.finish(task.ID, started.ID).want(t, 200, "").task(t); len(again.Files) != 1 || again.Version != 2 {
		t.Fatalf("%+v", again)
	}

	// Video ditonton langsung dari Google; server tidak pernah mengirim isinya.
	if id := driveID(t, h, started.ID); done.Files[0].DriveID == nil || *done.Files[0].DriveID != id || !fake.Shared(id) {
		t.Fatalf("video belum dapat ditonton: %+v", done.Files[0])
	}
	reader.do("GET", path+started.ID+"/content", "").want(t, 404, "NOT_FOUND")
	reader.do("GET", path+started.ID+"/content?download=1", "").want(t, 404, "NOT_FOUND")

	alvin.mutate("PATCH", "/tasks/"+task.ID, `{"expected_version":2,"kind":"flyer"}`).want(t, 422, "VALIDATION_FAILED")
	gone := alvin.removeFile(done, started.ID).want(t, 200, "").task(t)
	if len(gone.Files) != 0 || gone.Version != 3 {
		t.Fatalf("%+v", gone)
	}
	alvin.do("GET", path+started.ID+"/content", "").want(t, 404, "NOT_FOUND")
	alvin.mutate("PATCH", "/tasks/"+task.ID, `{"expected_version":3,"kind":"flyer"}`).want(t, 200, "")
	if got := testutil.Scalar(t, h.owner, `SELECT string_agg(action, ',' ORDER BY created_at) FROM task_activity_logs WHERE action LIKE 'file.%'`); got != "file.add,file.delete" {
		t.Fatal(got)
	}
}

func TestFileContent(t *testing.T) {
	t.Parallel()
	h, fake := newFileHarness(t)
	alvin, alvinID := signedIn(h, "alvin", "staff")
	reader, _ := signedIn(h, "lain", "staff")
	content := png + strings.Repeat("0123456789", 1000)
	task := alvin.attach(alvin.newTask(alvinID, `,"kind":"flyer"`).ID, "a.png", content)
	file := task.Files[0]
	path := "/tasks/" + task.ID + "/files/" + file.ID + "/content"
	if file.DriveID != nil || fake.Shared(driveID(t, h, file.ID)) {
		t.Fatalf("flyer terbuka lewat tautan: %+v", file)
	}
	got := reader.do("GET", path, "", "Range", "bytes=1-3")
	if got.status != 206 || got.body != "PNG" || got.header.Get("Content-Range") != fmt.Sprintf("bytes 1-3/%d", len(content)) ||
		got.header.Get("Content-Type") != "image/png" || got.header.Get("Cache-Control") != "private, no-store" ||
		got.header.Get("X-Content-Type-Options") != "nosniff" || !strings.HasPrefix(got.header.Get("Content-Disposition"), "inline;") {
		t.Fatalf("%d %q %v", got.status, got.body, got.header)
	}
	if got := reader.do("GET", path, ""); got.status != 206 || got.body != content {
		t.Fatalf("tanpa Range: %d, %d byte", got.status, len(got.body))
	}
	if got := reader.do("GET", path+"?download=1", "", "Range", "bytes=0-"); !strings.HasPrefix(got.header.Get("Content-Disposition"), "attachment;") {
		t.Fatal(got.header)
	}
	for _, bad := range []string{"bytes=999999-", "bytes=5-4", "bytes=-5", "bytes=0-1,3-4", "x"} {
		if got := reader.do("GET", path, "", "Range", bad); got.status != 416 || got.header.Get("Content-Range") != fmt.Sprintf("bytes */%d", len(content)) {
			t.Fatalf("%s: %d %v", bad, got.status, got.header)
		}
	}
}

// Isi yang ditolak tidak boleh sempat terbuka untuk umum.
func TestRejectedVideoStaysPrivate(t *testing.T) {
	t.Parallel()
	h, fake := newFileHarness(t)
	alvin, alvinID := signedIn(h, "alvin", "staff")
	task := alvin.newTask(alvinID, `,"kind":"content"`)
	bad := alvin.send(task.ID, "a.mp4", "<html><script>alert(1)</script>")
	alvin.finish(task.ID, bad.ID).want(t, 422, "VALIDATION_FAILED")
	if fake.Shared(driveID(t, h, bad.ID)) {
		t.Fatal("isi yang ditolak terbuka lewat tautan")
	}
}

func TestUploadIsChecked(t *testing.T) {
	t.Parallel()
	h, fake := newFileHarness(t)
	alvin, alvinID := signedIn(h, "alvin", "staff")
	task := alvin.newTask(alvinID, `,"kind":"content"`)
	if out := alvin.startFile(task.ID, "a.txt", 5).want(t, 422, "VALIDATION_FAILED"); out.Error.Fields["name"] == "" {
		t.Fatal(out.body)
	}
	if out := alvin.startFile(task.ID, "a.mp4", 0).want(t, 422, "VALIDATION_FAILED"); out.Error.Fields["size"] == "" {
		t.Fatal(out.body)
	}
	// Bukan video walau namanya .mp4.
	bad := alvin.send(task.ID, "a.mp4", "<html><script>alert(1)</script>")
	if out := alvin.finish(task.ID, bad.ID).want(t, 422, "VALIDATION_FAILED"); out.Error.Fields["file"] == "" {
		t.Fatal(out.body)
	}
	alvin.finish(task.ID, bad.ID).want(t, 404, "NOT_FOUND")
	// Selesai dipanggil sebelum isinya sampai; unggahan masih dapat dilanjutkan.
	var early upload
	_ = json.Unmarshal(alvin.startFile(task.ID, "a.mp4", 12).want(t, 201, "").Data, &early)
	alvin.finish(task.ID, early.ID).want(t, 422, "VALIDATION_FAILED")
	if got := count(t, h, "task_files WHERE id = '"+early.ID+"' AND removed_at IS NULL"); got != "1" {
		t.Fatal(got)
	}
	fake.Quota("1073741824", "5")
	alvin.startFile(task.ID, "a.mp4", 100).want(t, 409, "STORAGE_FULL")
	fake.Quota("1073741924", "0")
	alvin.startFile(task.ID, "a.mp4", 100).want(t, 201, "")
}

func TestAbandonedUpload(t *testing.T) {
	t.Parallel()
	h, _ := newFileHarness(t)
	alvin, alvinID := signedIn(h, "alvin", "staff")
	_, sultanID := signedIn(h, "sultan", "supervisor")
	task := alvin.act(alvin.newTask(alvinID, `,"kind":"content"`), "start", "").want(t, 200, "").task(t)
	alvin.startFile(task.ID, "a.mp4", 100).want(t, 201, "")
	alvin.ask(task, sultanID).want(t, 409, "FILE_REQUIRED")
	task = alvin.attach(task.ID, "b.mp4", mp4)
	if len(task.Files) != 1 || task.Files[0].Name != "b.mp4" {
		t.Fatalf("%+v", task.Files)
	}
	alvin.ask(task, sultanID).want(t, 200, "")
}

func TestVideoReplacement(t *testing.T) {
	t.Parallel()
	h, _ := newFileHarness(t)
	alvin, alvinID := signedIn(h, "alvin", "staff")
	task := alvin.newTask(alvinID, `,"kind":"content"`)
	first := alvin.attach(task.ID, "satu.mp4", mp4)
	next := alvin.send(task.ID, "dua.mp4", mp4+"2")
	if got := count(t, h, "task_files WHERE removed_at IS NOT NULL"); got != "0" {
		t.Fatal("video lama hilang sebelum penggantinya selesai")
	}
	task = alvin.finish(task.ID, next.ID).want(t, 200, "").task(t)
	if len(task.Files) != 1 || task.Files[0].ID != next.ID {
		t.Fatalf("%+v", task.Files)
	}
	if got := count(t, h, "task_files WHERE removed_at IS NOT NULL AND id = '"+first.Files[0].ID+"'"); got != "1" {
		t.Fatal(got)
	}
}

func TestFilePermissions(t *testing.T) {
	t.Parallel()
	h, _ := newFileHarness(t)
	alvin, alvinID := signedIn(h, "alvin", "staff")
	sultan, sultanID := signedIn(h, "sultan", "supervisor")
	other, _ := signedIn(h, "lain", "staff")
	task := alvin.act(alvin.newTask(alvinID, `,"kind":"flyer"`), "start", "").want(t, 200, "").task(t)
	task = alvin.attach(task.ID, "a.png", png)
	file := task.Files[0].ID
	pending := alvin.send(task.ID, "b.png", png)
	for _, c := range []*client{other, sultan} {
		c.startFile(task.ID, "a.png", 5).want(t, 403, "FORBIDDEN")
		c.finish(task.ID, pending.ID).want(t, 403, "FORBIDDEN")
	}
	other.removeFile(task, file).want(t, 403, "FORBIDDEN")
	if out := sultan.removeFile(task, file).want(t, 422, "VALIDATION_FAILED"); out.Error.Fields["admin_override_reason"] == "" {
		t.Fatal(out.body)
	}
	elsewhere := alvin.newTask(alvinID, `,"kind":"flyer"`)
	(&client{h: h}).do("GET", "/tasks/"+task.ID+"/files/"+file+"/content", "").want(t, 401, "SESSION_INVALID")
	alvin.do("GET", "/tasks/"+elsewhere.ID+"/files/"+file+"/content", "").want(t, 404, "NOT_FOUND")
	alvin.finish(elsewhere.ID, pending.ID).want(t, 404, "NOT_FOUND")
	alvin.removeFile(elsewhere, file).want(t, 404, "NOT_FOUND")

	locked := func(task taskReply, code string) {
		t.Helper()
		alvin.startFile(task.ID, "c.png", 5).want(t, 409, code)
		alvin.finish(task.ID, pending.ID).want(t, 409, code)
		alvin.removeFile(task, file).want(t, 409, code)
		if got := sultan.do("GET", "/tasks/"+task.ID+"/files/"+file+"/content", ""); got.status != 206 {
			t.Fatal(got.body)
		}
	}
	task = alvin.ask(task, sultanID).want(t, 200, "").task(t)
	locked(task, "INVALID_TRANSITION")
	task = sultan.decide(task, "approve", "").want(t, 200, "").task(t)
	locked(task, "REOPEN_REQUIRED")
	task = alvin.act(task, "archive", because).want(t, 200, "").task(t)
	locked(task, "TASK_ARCHIVED")
}

func TestReviewNeedsFile(t *testing.T) {
	t.Parallel()
	h, _ := newFileHarness(t)
	alvin, alvinID := signedIn(h, "alvin", "staff")
	sultan, sultanID := signedIn(h, "sultan", "supervisor")
	for kind, content := range map[string][2]string{"content": {"a.mp4", mp4}, "flyer": {"a.png", png}, "document": {"a.pdf", "%PDF-1.7"}} {
		task := alvin.act(alvin.newTask(alvinID, `,"kind":"`+kind+`"`), "start", "").want(t, 200, "").task(t)
		alvin.ask(task, sultanID).want(t, 409, "FILE_REQUIRED")
		alvin.ask(alvin.attach(task.ID, content[0], content[1]), sultanID).want(t, 200, "")
	}
	alvin.ask(alvin.act(alvin.newTask(alvinID, ""), "start", "").task(t), sultanID).want(t, 200, "")
	sultan.act(sultan.act(sultan.newTask(sultanID, `,"kind":"content"`), "start", "").task(t), "complete", "").want(t, 200, "")
}

func TestDriveDown(t *testing.T) {
	t.Parallel()
	h, fake := newFileHarness(t)
	alvin, alvinID := signedIn(h, "alvin", "staff")
	task := alvin.attach(alvin.newTask(alvinID, `,"kind":"flyer"`).ID, "a.png", png)
	pending := alvin.send(task.ID, "b.png", png)
	fake.Fail(503)
	alvin.startFile(task.ID, "c.png", 5).want(t, 503, "FILE_STORAGE_UNAVAILABLE")
	alvin.finish(task.ID, pending.ID).want(t, 503, "FILE_STORAGE_UNAVAILABLE")
	alvin.do("GET", "/tasks/"+task.ID+"/files/"+task.Files[0].ID+"/content", "").want(t, 503, "FILE_STORAGE_UNAVAILABLE")
	alvin.do("GET", "/tasks/"+task.ID, "").want(t, 200, "")
	alvin.mutate("PATCH", "/tasks/"+task.ID, fmt.Sprintf(`{"expected_version":%d,"title":"Tetap jalan"}`, task.Version)).want(t, 200, "")
	if logs := h.logs.String(); !strings.Contains(logs, "HTTP 503") || strings.Contains(logs, "rahasia") || strings.Contains(logs, "akses-") {
		t.Fatal(logs)
	}
	fake.Fail(0)
	alvin.finish(task.ID, pending.ID).want(t, 200, "")

	bare := newHarness(t)
	budi, budiID := signedIn(bare, "budi", "staff")
	budi.startFile(budi.newTask(budiID, `,"kind":"flyer"`).ID, "a.png", 5).want(t, 503, "FILE_STORAGE_UNAVAILABLE")
}

func TestFinishRaceWithReview(t *testing.T) {
	t.Parallel()
	h, _ := newFileHarness(t)
	alvin, alvinID := signedIn(h, "alvin", "staff")
	_, sultanID := signedIn(h, "sultan", "supervisor")
	for range 5 {
		task := alvin.act(alvin.newTask(alvinID, `,"kind":"flyer"`), "start", "").want(t, 200, "").task(t)
		task = alvin.attach(task.ID, "a.png", png)
		late := alvin.send(task.ID, "b.png", png)
		var finished, asked reply
		var wait sync.WaitGroup
		wait.Go(func() { finished = alvin.finish(task.ID, late.ID) })
		wait.Go(func() { asked = alvin.ask(task, sultanID) })
		wait.Wait()
		now := alvin.do("GET", "/tasks/"+task.ID, "").want(t, 200, "").task(t)
		switch {
		case finished.status == 200 && asked.status == 409 && now.Status == "in_progress" && len(now.Files) == 2:
		case finished.status == 409 && asked.status == 200 && now.Status == "review" && len(now.Files) == 1:
		default:
			t.Fatalf("finish %d, review %d: %s, %d file", finished.status, asked.status, now.Status, len(now.Files))
		}
	}
}

func TestTenFileLimit(t *testing.T) {
	t.Parallel()
	h, _ := newFileHarness(t)
	alvin, alvinID := signedIn(h, "alvin", "staff")
	task := alvin.newTask(alvinID, `,"kind":"document"`)
	for range 9 {
		alvin.attach(task.ID, "a.pdf", "%PDF-1.7")
	}
	uploads := []upload{alvin.send(task.ID, "x.pdf", "%PDF-1.7"), alvin.send(task.ID, "y.pdf", "%PDF-1.7")}
	status := make([]int, 2)
	var wait sync.WaitGroup
	for i := range uploads {
		wait.Go(func() { status[i] = alvin.finish(task.ID, uploads[i].ID).status })
	}
	wait.Wait()
	if status[0]+status[1] != 200+422 {
		t.Fatal(status)
	}
	if now := alvin.do("GET", "/tasks/"+task.ID, "").task(t); len(now.Files) != 10 {
		t.Fatal(len(now.Files))
	}
	alvin.startFile(task.ID, "z.pdf", 5).want(t, 422, "VALIDATION_FAILED")
}

func TestPurgeIsBoundedAndConcurrent(t *testing.T) {
	t.Parallel()
	h, fake := newFileHarness(t)
	server := httptest.NewServer(fake)
	defer server.Close()
	sultan, sultanID := signedIn(h, "sultan", "supervisor")
	task := sultan.newTask(sultanID, `,"kind":"flyer"`)
	for range 5 {
		task = sultan.attach(task.ID, "a.png", png)
		task = sultan.removeFile(task, task.Files[0].ID).want(t, 200, "").task(t)
	}
	if n, err := h.purge(server.URL, 2); err != nil || n != 2 {
		t.Fatalf("batas 2: %d %v", n, err)
	}
	var wait sync.WaitGroup
	for range 2 {
		wait.Go(func() {
			if _, err := h.purge(server.URL, 100); err != nil {
				t.Error(err)
			}
		})
	}
	wait.Wait()
	if got := count(t, h, "task_files WHERE purged_at IS NULL"); got != "0" {
		t.Fatal(got)
	}
}

func TestCronFilesNeedsSecret(t *testing.T) {
	t.Parallel()
	const secret, path = "synthetic-cron-secret-0123456789abcdef", "/internal/cron/files"
	fake := drivetest.New()
	server := httptest.NewServer(fake)
	defer server.Close()
	h := newHarness(t, func(values map[string]string) { driveEnv(values, server.URL); values["CRON_SECRET"] = secret })
	sultan, sultanID := signedIn(h, "sultan", "supervisor")
	task := sultan.attach(sultan.newTask(sultanID, `,"kind":"flyer"`).ID, "a.png", png)
	sultan.removeFile(task, task.Files[0].ID).want(t, 200, "")
	scheduler := &client{h: h}
	for _, wrong := range []string{"", "Bearer ", "Bearer salah", secret} {
		scheduler.do("GET", path, "", "Authorization", wrong).want(t, 401, "SESSION_INVALID")
	}
	sultan.do("GET", path, "").want(t, 401, "SESSION_INVALID")
	if out := scheduler.do("GET", path, "", "Authorization", "Bearer "+secret).want(t, 200, ""); !strings.Contains(out.body, `"purged":1`) || !strings.Contains(out.header.Get("Cache-Control"), "no-store") {
		t.Fatal(out.body, out.header)
	}
	// Tanpa CRON_SECRET endpoint selalu tertutup.
	closed := &client{h: newHarness(t)}
	closed.do("GET", path, "", "Authorization", "Bearer ").want(t, 401, "SESSION_INVALID")
}

func TestPurgeFiles(t *testing.T) {
	t.Parallel()
	h, fake := newFileHarness(t)
	server := httptest.NewServer(fake)
	defer server.Close()
	sultan, sultanID := signedIn(h, "sultan", "supervisor")
	finished := func(kind, name, content string, age string) (taskReply, string) {
		task := sultan.act(sultan.newTask(sultanID, `,"kind":"`+kind+`"`), "start", "").want(t, 200, "").task(t)
		task = sultan.attach(task.ID, name, content)
		task = sultan.act(task, "complete", "").want(t, 200, "").task(t)
		testutil.Exec(t, h.owner, `UPDATE tasks SET completed_at = now() - $2::interval WHERE id = $1`, task.ID, age)
		return task, driveID(t, h, task.Files[0].ID)
	}
	old, oldDrive := finished("content", "lama.mp4", mp4, "7 days 1 minute")
	_, freshDrive := finished("content", "baru.mp4", mp4, "6 days 23 hours")
	reopened, reopenedDrive := finished("content", "dibuka.mp4", mp4, "8 days")
	sultan.act(reopened, "reopen", because).want(t, 200, "")
	_, flyerDrive := finished("flyer", "flyer.png", png, "90 days")
	archived := sultan.attach(sultan.newTask(sultanID, `,"kind":"content"`).ID, "arsip.mp4", mp4)
	archivedDrive := driveID(t, h, archived.Files[0].ID)
	sultan.act(archived, "archive", because).want(t, 200, "")
	testutil.Exec(t, h.owner, `UPDATE tasks SET archived_at = now() - interval '8 days' WHERE id = $1`, archived.ID)
	open := sultan.newTask(sultanID, `,"kind":"flyer"`)
	deleted := sultan.attach(open.ID, "hapus.png", png)
	deletedDrive := driveID(t, h, deleted.Files[0].ID)
	sultan.removeFile(deleted, deleted.Files[0].ID).want(t, 200, "")
	stale, young := sultan.send(open.ID, "tinggal.png", png), sultan.send(open.ID, "jalan.png", png)
	staleDrive, youngDrive := driveID(t, h, stale.ID), driveID(t, h, young.ID)
	testutil.Exec(t, h.owner, `UPDATE task_files SET created_at = now() - interval '25 hours' WHERE id = $1`, stale.ID)

	fake.Fail(500)
	if n, err := h.purge(server.URL, 100); err == nil || n != 0 {
		t.Fatalf("Drive gagal tetapi purge = %d, %v", n, err)
	}
	fake.Fail(0)
	if n, err := h.purge(server.URL, 100); err != nil || n != 4 {
		t.Fatalf("purge = %d, %v", n, err)
	}
	if n, err := h.purge(server.URL, 100); err != nil || n != 0 {
		t.Fatalf("purge kedua = %d, %v", n, err)
	}
	for id, want := range map[string]bool{oldDrive: false, archivedDrive: false, deletedDrive: false, staleDrive: false,
		freshDrive: true, reopenedDrive: true, flyerDrive: true, youngDrive: true} {
		if fake.Has(id) != want {
			t.Errorf("%s tersimpan = %v", id, !want)
		}
	}
	now := sultan.do("GET", "/tasks/"+old.ID, "").want(t, 200, "").task(t)
	if len(now.Files) != 1 || now.Files[0].RemovedAt == nil || now.Files[0].DriveID != nil || now.Files[0].Name != "lama.mp4" {
		t.Fatalf("riwayat video hilang: %+v", now.Files)
	}
	sultan.do("GET", "/tasks/"+old.ID+"/files/"+now.Files[0].ID+"/content", "").want(t, 404, "NOT_FOUND")
	sultan.finish(open.ID, stale.ID).want(t, 404, "NOT_FOUND")
	// Setelah dibuka kembali, video harus diunggah ulang sebelum review.
	_, alvinID := signedIn(h, "alvin", "staff")
	now = sultan.act(now, "reopen", because).want(t, 200, "").task(t)
	sultan.ask(now, alvinID).want(t, 409, "FILE_REQUIRED")
	if now = sultan.attach(now.ID, "ulang.mp4", mp4); len(now.Files) != 1 || now.Files[0].Name != "ulang.mp4" {
		t.Fatalf("%+v", now.Files)
	}
}
