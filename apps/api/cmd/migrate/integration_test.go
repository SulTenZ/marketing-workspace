package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pressly/goose/v3/lock"
	"unggulmart/marketing-workspace/apps/api/internal/platform/db"
)

const migrations = "../../../../db/migrations"

// newDatabase membuat database kosong pada server disposable. Jalankan melalui
// `pnpm test:db`; tanpa TEST_DATABASE_URL test dilewati.
func newDatabase(t *testing.T) (string, *sql.DB) {
	t.Helper()
	raw := os.Getenv("TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("TEST_DATABASE_URL tidak ada; jalankan pnpm test:db")
	}
	target, err := url.Parse(raw)
	if err != nil || target.Hostname() != "127.0.0.1" {
		t.Fatal("TEST_DATABASE_URL harus server disposable di 127.0.0.1")
	}
	admin := open(t, raw)
	name := "um_test_" + strings.ToLower(rand.Text())
	exec(t, admin, "CREATE DATABASE "+name)
	t.Cleanup(func() { exec(t, admin, "DROP DATABASE "+name+" WITH (FORCE)") })
	target.Path = "/" + name
	return target.String(), open(t, target.String())
}

func open(t *testing.T, url string) *sql.DB {
	t.Helper()
	conn, _, err := db.OpenDirect(url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func exec(t *testing.T, conn *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := conn.Exec(query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

func scalar(t *testing.T, conn *sql.DB, query string) string {
	t.Helper()
	var value string
	if err := conn.QueryRow(query).Scan(&value); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return value
}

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
	target, conn := newDatabase(t)
	out, err := up(t.Context(), target, migrations)
	if err != nil || !strings.Contains(out, "OK 00001_foundation.sql") {
		t.Fatalf("%v\n%s", err, out)
	}
	tables := scalar(t, conn, `SELECT string_agg(tablename, ',' ORDER BY tablename) FROM pg_tables WHERE schemaname = 'public'`)
	if tables != "audit_logs,auth_rate_limits,goose_db_version,sessions,users,workspace_settings" {
		t.Fatal(tables)
	}
	if scalar(t, conn, `SELECT count(*) FROM information_schema.columns WHERE table_name = 'audit_logs' AND column_name = 'event_id'`) != "0" {
		t.Fatal("audit_logs.event_id baru boleh ada pada M4")
	}
	exec(t, conn, `UPDATE workspace_settings SET default_reminder_time = '10:30'`)
	if out, err = up(t.Context(), target, migrations); err != nil || !strings.Contains(out, "Selesai: 0 migration") {
		t.Fatalf("rerun bukan no-op: %v\n%s", err, out)
	}
	if got := scalar(t, conn, `SELECT default_reminder_time::text FROM workspace_settings`); got != "10:30:00" {
		t.Fatalf("rerun mengubah data: %s", got)
	}
}

func TestLockBlocksConcurrentRunners(t *testing.T) {
	target, conn := newDatabase(t)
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
	if scalar(t, conn, `SELECT count(*) FROM pg_tables WHERE schemaname = 'public' AND tablename = 'users'`) != "0" {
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
		if strings.Contains(got.out, "Selesai: 1 migration") {
			applied++
		}
	}
	if applied != 1 {
		t.Fatalf("migration diterapkan oleh %d runner", applied)
	}
}

func TestFailedMigrationRollsBackAndCanBeRetried(t *testing.T) {
	target, conn := newDatabase(t)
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
	if got := scalar(t, conn, `SELECT max(version_id) FROM goose_db_version`); got != "1" {
		t.Fatalf("versi setelah gagal: %s", got)
	}
	if scalar(t, conn, `SELECT count(*) FROM pg_tables WHERE tablename = 'partial'`) != "0" {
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
	exec(t, conn, `INSERT INTO users (id, username, email, display_name, password_hash, role)
		VALUES ($1, 'Pengguna', 'pengguna@example.invalid', 'Pengguna Uji', 'synthetic', 'supervisor')`, userA)
}

func TestSchemaConstraints(t *testing.T) {
	target, conn := newDatabase(t)
	if _, err := up(t.Context(), target, migrations); err != nil {
		t.Fatal(err)
	}
	seedUser(t, conn)
	exec(t, conn, `INSERT INTO sessions (id, user_id, token_hash, csrf_token_hash, expires_at, idle_expires_at)
		VALUES (gen_random_uuid(), $1, sha256('a'), 'x', now() + interval '7 days', now() + interval '1 day')`, userA)
	exec(t, conn, `INSERT INTO audit_logs (id, actor_id, entity_type, action, request_id, operation_key)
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
	exec(t, conn, user("b", "NULL", "B", "staff"))
	exec(t, conn, strings.NewReplacer(userB, opKey, "'b'", "'c'").Replace(user("b", "NULL", "B", "staff")))
}

func TestRuntimeRoleThroughPool(t *testing.T) {
	target, conn := newDatabase(t)
	if _, err := up(t.Context(), target, migrations); err != nil {
		t.Fatal(err)
	}
	seedUser(t, conn)
	login, password := "app_"+strings.ToLower(rand.Text()), rand.Text()
	exec(t, conn, `CREATE ROLE `+login+` LOGIN PASSWORD '`+password+`' IN ROLE marketing_app`)
	t.Cleanup(func() { exec(t, conn, "DROP ROLE "+login) })
	runtime, _ := url.Parse(target)
	runtime.User = url.UserPassword(login, password)
	pool, err := db.OpenPool(t.Context(), runtime.String())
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
		`ALTER TABLE audit_logs DISABLE TRIGGER ALL`,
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
	if got := scalar(t, conn, `SELECT display_name FROM users`); got != "Pengguna Uji" {
		t.Fatalf("mutasi tersimpan tanpa audit: %s", got)
	}
}

func TestStatusReportsPending(t *testing.T) {
	target, _ := newDatabase(t)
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
