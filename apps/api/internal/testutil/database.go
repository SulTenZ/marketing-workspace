// Package testutil menyediakan PostgreSQL disposable untuk test integrasi.
package testutil

import (
	"crypto/rand"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/pressly/goose/v3"
	"unggulmart/marketing-workspace/apps/api/internal/platform/db"
)

// MigrationsDir menunjuk db/migrations tanpa bergantung pada package pemanggil.
func MigrationsDir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "../../../../db/migrations")
}

// NewDatabase membuat database kosong dan mengembalikan URL serta koneksi pemilik.
// Jalankan melalui `pnpm test:db`; tanpa TEST_DATABASE_URL test dilewati.
func NewDatabase(t *testing.T) (string, *sql.DB) {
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
	Exec(t, admin, "CREATE DATABASE "+name)
	t.Cleanup(func() { Exec(t, admin, "DROP DATABASE "+name+" WITH (FORCE)") })
	target.Path = "/" + name
	return target.String(), open(t, target.String())
}

// Role marketing_app berlaku se-cluster; test paralel tidak boleh membuatnya bersamaan.
var migrating sync.Mutex

// NewMigratedDatabase mengembalikan URL login runtime (anggota marketing_app) pada
// schema terbaru, serta koneksi pemilik untuk memeriksa hasil.
func NewMigratedDatabase(t *testing.T) (string, *sql.DB) {
	t.Helper()
	target, owner := NewDatabase(t)
	provider, err := goose.NewProvider(goose.DialectPostgres, owner, os.DirFS(MigrationsDir()))
	if err != nil {
		t.Fatal(err)
	}
	migrating.Lock()
	_, err = provider.Up(t.Context())
	migrating.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	return AppURL(t, target, owner), owner
}

// AppURL membuat login sementara dengan hak runtime.
func AppURL(t *testing.T, target string, owner *sql.DB) string {
	t.Helper()
	login, password := "app_"+strings.ToLower(rand.Text()), rand.Text()
	Exec(t, owner, "CREATE ROLE "+login+" LOGIN PASSWORD '"+password+"' IN ROLE marketing_app")
	t.Cleanup(func() { Exec(t, owner, "DROP ROLE "+login) })
	app, _ := url.Parse(target)
	app.User = url.UserPassword(login, password)
	return app.String()
}

func Exec(t *testing.T, conn *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := conn.Exec(query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

func Scalar(t *testing.T, conn *sql.DB, query string) string {
	t.Helper()
	var value string
	if err := conn.QueryRow(query).Scan(&value); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return value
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
