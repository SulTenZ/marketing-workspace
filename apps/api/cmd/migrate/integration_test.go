package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pressly/goose/v3/lock"
	"unggulmart/marketing-workspace/apps/api/internal/platform/db"
	"unggulmart/marketing-workspace/apps/api/internal/testutil"
)

var migrations = testutil.MigrationsDir()

func up(ctx context.Context, url, dir string) (string, error) {
	var out strings.Builder
	err := run(ctx, []string{"-dir", dir, "up"}, url, &out)
	return out.String(), err
}

func sqlState(err error) string {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return pg.Code
	}
	return ""
}

func TestMigrateEmptyDatabaseAndRerun(t *testing.T) {
	target, conn := testutil.NewDatabase(t)
	out, err := up(t.Context(), target, migrations)
	if err != nil || !strings.Contains(out, "OK 00001_foundation.sql") || !strings.Contains(out, "OK 00002_tasks.sql") {
		t.Fatalf("%v\n%s", err, out)
	}
	tables := testutil.Scalar(t, conn, `SELECT string_agg(tablename, ',' ORDER BY tablename) FROM pg_tables WHERE schemaname = 'public'`)
	if tables != "audit_logs,auth_rate_limits,calendar_events,goose_db_version,notifications,sessions,task_activity_logs,task_checklist_items,task_comments,task_files,task_reviews,tasks,users,workspace_settings" {
		t.Fatal(tables)
	}
	if testutil.Scalar(t, conn, `SELECT count(*) FROM information_schema.columns WHERE table_schema = 'public' AND column_name = 'reminder_id'`) != "0" {
		t.Fatal("referensi reminder baru boleh ada mulai M5")
	}
	testutil.Exec(t, conn, `UPDATE workspace_settings SET default_reminder_time = '10:30'`)
	if out, err = up(t.Context(), target, migrations); err != nil || !strings.Contains(out, "Selesai: 0 migration") {
		t.Fatalf("rerun bukan no-op: %v\n%s", err, out)
	}
	if got := testutil.Scalar(t, conn, `SELECT default_reminder_time::text FROM workspace_settings`); got != "10:30:00" {
		t.Fatalf("rerun mengubah data: %s", got)
	}
}

func TestLockBlocksConcurrentRunners(t *testing.T) {
	target, conn := testutil.NewDatabase(t)
	holder, err := conn.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Close()
	if _, err := holder.ExecContext(t.Context(), "SELECT pg_advisory_lock($1)", lock.DefaultLockID); err != nil {
		t.Fatal(err)
	}
	short, cancel := context.WithTimeout(t.Context(), 1500*time.Millisecond)
	defer cancel()
	if _, err := up(short, target, migrations); err == nil {
		t.Fatal("runner berjalan walau lock dipegang proses lain")
	}
	if testutil.Scalar(t, conn, `SELECT count(*) FROM pg_tables WHERE schemaname = 'public' AND tablename = 'users'`) != "0" {
		t.Fatal("schema berubah tanpa lock")
	}

	// Dua runner menunggu lock yang sama; setelah dilepas tepat satu yang menerapkan.
	type result struct {
		out string
		err error
	}
	results := make(chan result, 2)
	for range 2 {
		go func() {
			out, err := up(t.Context(), target, migrations)
			results <- result{out, err}
		}()
	}
	time.Sleep(300 * time.Millisecond)
	if _, err := holder.ExecContext(t.Context(), "SELECT pg_advisory_unlock($1)", lock.DefaultLockID); err != nil {
		t.Fatal(err)
	}
	applied := 0
	for range 2 {
		got := <-results
		if got.err != nil {
			t.Fatal(got.err)
		}
		if strings.Contains(got.out, "OK 00001") {
			applied++
		}
	}
	if applied != 1 {
		t.Fatalf("migration diterapkan oleh %d runner", applied)
	}
}

func TestFailedMigrationRollsBackAndCanBeRetried(t *testing.T) {
	target, conn := testutil.NewDatabase(t)
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("-- +goose Up\n"+body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("00001_ok.sql", "CREATE TABLE first (id int);")
	write("00002_bad.sql", "CREATE TABLE partial (id int);\nSELECT missing_column FROM first;")
	if _, err := up(t.Context(), target, dir); err == nil {
		t.Fatal("migration rusak dianggap berhasil")
	}
	if got := testutil.Scalar(t, conn, `SELECT max(version_id) FROM goose_db_version`); got != "1" {
		t.Fatalf("versi setelah gagal: %s", got)
	}
	if testutil.Scalar(t, conn, `SELECT count(*) FROM pg_tables WHERE tablename = 'partial'`) != "0" {
		t.Fatal("migration gagal meninggalkan perubahan sebagian")
	}
	write("00002_bad.sql", "CREATE TABLE partial (id int);")
	if _, err := up(t.Context(), target, dir); err != nil {
		t.Fatalf("tidak dapat dilanjutkan setelah diperbaiki: %v", err)
	}
}

const (
	userA = "00000000-0000-0000-0000-00000000000a"
	userB = "00000000-0000-0000-0000-00000000000b"
	opKey = "00000000-0000-0000-0000-0000000000ff"
)

func seedUser(t *testing.T, conn *sql.DB) {
	testutil.Exec(t, conn, `INSERT INTO users (id, username, email, display_name, password_hash, role)
		VALUES ($1, 'Pengguna', 'pengguna@example.invalid', 'Pengguna Uji', 'synthetic', 'supervisor')`, userA)
}

func TestSchemaConstraints(t *testing.T) {
	target, conn := testutil.NewDatabase(t)
	if _, err := up(t.Context(), target, migrations); err != nil {
		t.Fatal(err)
	}
	seedUser(t, conn)
	testutil.Exec(t, conn, `INSERT INTO sessions (id, user_id, token_hash, csrf_token_hash, expires_at, idle_expires_at)
		VALUES (gen_random_uuid(), $1, sha256('a'), 'x', now() + interval '7 days', now() + interval '1 day')`, userA)
	testutil.Exec(t, conn, `INSERT INTO audit_logs (id, actor_id, entity_type, action, request_id, operation_key)
		VALUES (gen_random_uuid(), $1, 'user', 'create', 'req', $2)`, userA, opKey)

	user := func(username, email, display, role string) string {
		return `INSERT INTO users (id, username, email, display_name, password_hash, role)
			VALUES ('` + userB + `', '` + username + `', ` + email + `, '` + display + `', 'h', '` + role + `')`
	}
	session := func(hash, idle string) string {
		return `INSERT INTO sessions (id, user_id, token_hash, csrf_token_hash, expires_at, idle_expires_at)
			VALUES (gen_random_uuid(), '` + userA + `', ` + hash + `, 'x', now() + interval '1 day', now() + interval '` + idle + `')`
	}
	const check, unique = "23514", "23505"
	for name, test := range map[string]struct{ query, state string }{
		"username beda huruf":         {user("PENGGUNA", "NULL", "B", "staff"), unique},
		"email beda huruf":            {user("b", "'PENGGUNA@example.invalid'", "B", "staff"), unique},
		"username seperti email":      {user("b@c", "NULL", "B", "staff"), check},
		"username kosong":             {user(" ", "NULL", "B", "staff"), check},
		"email tanpa @":               {user("b", "'pengguna'", "B", "staff"), check},
		"nama kosong":                 {user("b", "NULL", " ", "staff"), check},
		"role tidak dikenal":          {user("b", "NULL", "B", "admin"), check},
		"token bukan hash":            {session("'plaintext'", "1 hour"), check},
		"token duplikat":              {session("sha256('a')", "1 hour"), unique},
		"idle melewati absolute":      {session("sha256('b')", "2 days"), check},
		"settings kedua":              {`INSERT INTO workspace_settings (id) VALUES (2)`, check},
		"operation key actor sama":    {`INSERT INTO audit_logs (id, actor_id, entity_type, action, request_id, operation_key) VALUES (gen_random_uuid(), '` + userA + `', 'user', 'x', 'r', '` + opKey + `')`, unique},
		"rate limit negatif":          {`INSERT INTO auth_rate_limits VALUES ('x', now(), -1, NULL, now())`, check},
		"session tanpa user":          {strings.Replace(session("sha256('c')", "1 hour"), userA, userB, 1), "23503"},
		"hapus user yang direferensi": {`DELETE FROM users`, "23"},
	} {
		if _, err := conn.Exec(test.query); !strings.HasPrefix(sqlState(err), test.state) || err == nil {
			t.Errorf("%s: got %v, want SQLSTATE %s", name, err, test.state)
		}
	}
	// Email kosong boleh dimiliki lebih dari satu akun.
	testutil.Exec(t, conn, user("b", "NULL", "B", "staff"))
	testutil.Exec(t, conn, strings.NewReplacer(userB, opKey, "'b'", "'c'").Replace(user("b", "NULL", "B", "staff")))
}

// Database M1 yang sudah berisi data harus naik ke M2 tanpa kehilangan apa pun.
func TestUpgradeFromFoundation(t *testing.T) {
	target, conn := testutil.NewDatabase(t)
	dir := t.TempDir()
	foundation, err := os.ReadFile(filepath.Join(migrations, "00001_foundation.sql"))
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "00001_foundation.sql"), foundation, 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
	if _, err := up(t.Context(), target, dir); err != nil {
		t.Fatal(err)
	}
	seedUser(t, conn)
	out, err := up(t.Context(), target, migrations)
	if err != nil || strings.Contains(out, "OK 00001") || !strings.Contains(out, "OK 00002_tasks.sql") {
		t.Fatalf("%v\n%s", err, out)
	}
	testutil.Exec(t, conn, `INSERT INTO tasks (id, title, creator_id, assignee_id) VALUES (gen_random_uuid(), 'Uji', $1, $1)`, userA)
}

// Data M2 yang sudah ada tetap utuh dan menjadi tipe Lainnya.
func TestUpgradeFromTasks(t *testing.T) {
	target, conn := testutil.NewDatabase(t)
	dir := t.TempDir()
	for _, name := range []string{"00001_foundation.sql", "00002_tasks.sql"} {
		body, err := os.ReadFile(filepath.Join(migrations, name))
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, name), body, 0o600)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := up(t.Context(), target, dir); err != nil {
		t.Fatal(err)
	}
	seedUser(t, conn)
	testutil.Exec(t, conn, `INSERT INTO tasks (id, title, creator_id, assignee_id) VALUES ($1, 'Lama', $2, $2)`, opKey, userA)
	testutil.Exec(t, conn, `INSERT INTO task_comments (id, task_id, author_id, body) VALUES (gen_random_uuid(), $1, $2, 'Lama')`, opKey, userA)
	if _, err := up(t.Context(), target, migrations); err != nil {
		t.Fatal(err)
	}
	if got := testutil.Scalar(t, conn, `SELECT kind || ':' || body FROM tasks JOIN task_comments ON task_id = tasks.id`); got != "other:Lama" {
		t.Fatal(got)
	}
}

// Keputusan review yang sudah final tidak dapat diubah, bahkan oleh pemilik schema.
func TestReviewRoundsAreFinal(t *testing.T) {
	target, conn := testutil.NewDatabase(t)
	if _, err := up(t.Context(), target, migrations); err != nil {
		t.Fatal(err)
	}
	seedUser(t, conn)
	testutil.Exec(t, conn, `INSERT INTO users (id, username, display_name, password_hash, role) VALUES ($1, 'b', 'B', 'h', 'staff')`, userB)
	testutil.Exec(t, conn, `INSERT INTO tasks (id, title, creator_id, assignee_id) VALUES ($1, 'Uji', $2, $2)`, opKey, userA)
	round := func(n int) string {
		return fmt.Sprintf(`INSERT INTO task_reviews (id, task_id, round, requested_by, reviewer_id, content_revision) SELECT gen_random_uuid(), '%s', %d, '%s', id, 1 FROM users WHERE username = 'b'`, opKey, n, userA)
	}
	testutil.Exec(t, conn, round(1))
	for name, test := range map[string][2]string{
		"dua putaran terbuka":   {round(2), "23505"},
		"revisi tanpa catatan":  {`UPDATE task_reviews SET status = 'changes_requested', decided_at = now(), decided_by = reviewer_id`, "23514"},
		"keputusan tanpa waktu": {`UPDATE task_reviews SET status = 'approved'`, "23514"},
	} {
		if _, err := conn.Exec(test[0]); sqlState(err) != test[1] {
			t.Errorf("%s: %v", name, err)
		}
	}
	testutil.Exec(t, conn, `UPDATE task_reviews SET status = 'approved', decided_at = now(), decided_by = reviewer_id`)
	for _, query := range []string{`UPDATE task_reviews SET status = 'cancelled', note = 'x'`, `DELETE FROM task_reviews`} {
		if _, err := conn.Exec(query); sqlState(err) != "23514" {
			t.Errorf("%s: %v", query, err)
		}
	}
}

func TestTaskConstraints(t *testing.T) {
	target, conn := testutil.NewDatabase(t)
	if _, err := up(t.Context(), target, migrations); err != nil {
		t.Fatal(err)
	}
	seedUser(t, conn)
	testutil.Exec(t, conn, `INSERT INTO tasks (id, title, creator_id, assignee_id) VALUES ($1, 'Uji', $2, $2)`, opKey, userA)
	insert := `INSERT INTO tasks (id, title, creator_id, assignee_id, status, completed_at, completed_by, completion_method) VALUES (gen_random_uuid(), 'Uji', '` + userA + `', '` + userA + `', `
	for name, query := range map[string]string{
		"done tanpa metadata":      `UPDATE tasks SET status = 'done'`,
		"done sebagian":            insert + `'done', now(), NULL, 'direct')`,
		"metadata pada todo":       insert + `'todo', now(), '` + userA + `', 'direct')`,
		"status liar":              `UPDATE tasks SET status = 'overdue'`,
		"dua tenggat":              `UPDATE tasks SET due_date = '2026-01-01', due_at = now()`,
		"judul kosong":             `UPDATE tasks SET title = ' '`,
		"reviewer sama dengan PIC": `UPDATE tasks SET reviewer_id = assignee_id`,
		"tipe liar":                `UPDATE tasks SET kind = 'reels'`,
		"arsip tanpa pelaku":       `UPDATE tasks SET archived_at = now()`,
		"file siap tanpa waktu":    `INSERT INTO task_files (id, task_id, uploaded_by, name, media_type, size, drive_id, status) VALUES (gen_random_uuid(), '` + opKey + `', '` + userA + `', 'x', 'image/png', 1, 'd', 'ready')`,
		"file kosong":              `INSERT INTO task_files (id, task_id, uploaded_by, name, media_type, size, drive_id) VALUES (gen_random_uuid(), '` + opKey + `', '` + userA + `', 'x', 'image/png', 0, 'd')`,
	} {
		if _, err := conn.Exec(query); sqlState(err) != "23514" {
			t.Errorf("%s: got %v, want 23514", name, err)
		}
	}
	testutil.Exec(t, conn, insert+`'done', now(), '`+userA+`', 'direct')`)
}

func TestEventConstraints(t *testing.T) {
	target, conn := testutil.NewDatabase(t)
	if _, err := up(t.Context(), target, migrations); err != nil {
		t.Fatal(err)
	}
	seedUser(t, conn)
	insert := func(columns, values string) string {
		return `INSERT INTO calendar_events (id, title, category, scale, creator_id, pic_id, is_all_day, ` + columns + `)
			VALUES (gen_random_uuid(), 'Uji', 'event', 'small', '` + userA + `', '` + userA + `', ` + values + `)`
	}
	testutil.Exec(t, conn, insert("start_date, end_date", "true, '2026-11-07', '2026-11-08'"))
	testutil.Exec(t, conn, insert("starts_at, ends_at", "false, now(), now() + interval '1 hour'"))
	for name, query := range map[string]string{
		"akhir tidak eksklusif":  insert("start_date, end_date", "true, '2026-11-07', '2026-11-07'"),
		"seharian tanpa tanggal": insert("starts_at, ends_at", "true, now(), now() + interval '1 hour'"),
		"berjam dengan tanggal":  insert("start_date, end_date", "false, '2026-11-07', '2026-11-08'"),
		"dua bentuk jadwal":      insert("start_date, end_date, starts_at, ends_at", "true, '2026-11-07', '2026-11-08', now(), now() + interval '1 hour'"),
		"seharian tanpa akhir":   insert("start_date", "true, '2026-11-07'"),
		"berjam tanpa durasi":    insert("starts_at, ends_at", "false, now(), now()"),
		"kategori task":          `UPDATE calendar_events SET category = 'task'`,
		"arsip tanpa pelaku":     `UPDATE calendar_events SET archived_at = now()`,
		"inbox tanpa sumber":     `INSERT INTO notifications (id, user_id, type, dedupe_key, title, body) VALUES (gen_random_uuid(), '` + userA + `', 'task_assigned', 'a', 'a', 'a')`,
	} {
		if _, err := conn.Exec(query); sqlState(err) != "23514" {
			t.Errorf("%s: got %v, want 23514", name, err)
		}
	}
}

// Inbox dan tugas dari M3 tetap utuh saat referensi event ditambahkan.
func TestUpgradeToEvents(t *testing.T) {
	target, conn := testutil.NewDatabase(t)
	dir := t.TempDir()
	for _, name := range []string{"00001_foundation.sql", "00002_tasks.sql", "00003_review.sql", "00004_files.sql"} {
		body, err := os.ReadFile(filepath.Join(migrations, name))
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, name), body, 0o600)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := up(t.Context(), target, dir); err != nil {
		t.Fatal(err)
	}
	seedUser(t, conn)
	testutil.Exec(t, conn, `INSERT INTO tasks (id, title, creator_id, assignee_id) VALUES ($1, 'Lama', $2, $2)`, opKey, userA)
	testutil.Exec(t, conn, `INSERT INTO notifications (id, user_id, type, task_id, dedupe_key, title, body) VALUES (gen_random_uuid(), $1, 'task_assigned', $2, 'a', 'a', 'a')`, userA, opKey)
	if _, err := up(t.Context(), target, migrations); err != nil {
		t.Fatal(err)
	}
	if got := testutil.Scalar(t, conn, `SELECT count(*) FROM notifications n JOIN tasks t ON t.id = n.task_id WHERE t.event_id IS NULL AND n.event_id IS NULL`); got != "1" {
		t.Fatal(got)
	}
}

func TestRuntimeRoleThroughPool(t *testing.T) {
	target, conn := testutil.NewDatabase(t)
	if _, err := up(t.Context(), target, migrations); err != nil {
		t.Fatal(err)
	}
	seedUser(t, conn)
	pool, err := db.OpenPool(t.Context(), testutil.AppURL(t, target, conn))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	const audit = `INSERT INTO audit_logs (id, actor_id, entity_type, action, request_id) VALUES (gen_random_uuid(), $1, 'user', 'x', 'r')`
	for _, allowed := range []string{
		`UPDATE users SET version = version + 1 WHERE id = $1`,
		audit,
		`UPDATE workspace_settings SET version = version + 1, updated_by = $1`,
		`DELETE FROM sessions WHERE user_id = $1`,
		`INSERT INTO tasks (id, title, creator_id, assignee_id) VALUES (gen_random_uuid(), 'Uji', $1, $1)`,
	} {
		if _, err := pool.Exec(t.Context(), allowed, userA); err != nil {
			t.Errorf("%s: %v", allowed, err)
		}
	}
	// PostgreSQL hanya memberi warning untuk GRANT tanpa wewenang; UPDATE di bawah
	// membuktikan hak itu memang tidak bertambah.
	_, _ = pool.Exec(t.Context(), `GRANT UPDATE, DELETE ON audit_logs TO marketing_app`)
	for _, denied := range []string{
		`UPDATE audit_logs SET action = 'palsu'`, `DELETE FROM audit_logs`, `TRUNCATE audit_logs`,
		`DELETE FROM users`, `DELETE FROM workspace_settings`, `INSERT INTO workspace_settings DEFAULT VALUES`,
		`CREATE TABLE liar (id int)`, `DROP TABLE audit_logs`, `SELECT * FROM goose_db_version`,
		`ALTER TABLE audit_logs DISABLE TRIGGER ALL`, `DELETE FROM tasks`, `DELETE FROM calendar_events`,
		`UPDATE task_activity_logs SET action = 'palsu'`, `DELETE FROM task_activity_logs`,
		`UPDATE task_comments SET author_id = author_id`, `DELETE FROM task_comments`,
	} {
		if _, err := pool.Exec(t.Context(), denied); sqlState(err) != "42501" {
			t.Errorf("%s: got %v, want 42501", denied, err)
		}
	}

	// Audit yang gagal harus ikut membatalkan mutasi dalam transaksi yang sama.
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	_, _ = tx.Exec(t.Context(), `UPDATE users SET display_name = 'Berubah' WHERE id = $1`, userA)
	if _, err := tx.Exec(t.Context(), audit, userB); sqlState(err) != "23503" {
		t.Fatalf("audit actor tidak dikenal: %v", err)
	}
	_ = tx.Rollback(t.Context())
	if got := testutil.Scalar(t, conn, `SELECT display_name FROM users`); got != "Pengguna Uji" {
		t.Fatalf("mutasi tersimpan tanpa audit: %s", got)
	}
}

func TestStatusReportsPending(t *testing.T) {
	target, _ := testutil.NewDatabase(t)
	var out strings.Builder
	if err := run(t.Context(), []string{"-dir", migrations, "status"}, target, &out); err != nil || !strings.Contains(out.String(), "pending") {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if err := run(t.Context(), []string{"-dir", migrations, "up"}, target, io.Discard); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := run(t.Context(), []string{"-dir", migrations, "status"}, target, &out); err != nil || !strings.Contains(out.String(), "applied") {
		t.Fatalf("%v\n%s", err, out.String())
	}
}
