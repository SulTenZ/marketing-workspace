package main

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"unggulmart/marketing-workspace/apps/api/internal/auth"
	"unggulmart/marketing-workspace/apps/api/internal/testutil"
	"unggulmart/marketing-workspace/apps/api/internal/users"
)

const secret = "frasa sandi rahasia"

func answers(values ...string) func(string) (string, error) {
	return func(string) (string, error) {
		if len(values) == 0 {
			return "", errors.New("prompt tidak diharapkan")
		}
		value := values[0]
		values = values[1:]
		return value, nil
	}
}

func TestRunRejectsBadInputBeforeDatabase(t *testing.T) {
	const local = "postgres://u:private@127.0.0.1:1/db"
	valid := []string{"-username", "pengguna", "-name", "Pengguna"}
	for name, test := range map[string]struct {
		args []string
		url  string
		read func(string) (string, error)
		want string
	}{
		"password argumen": {append(valid, "-password", secret), local, answers(), "pemakaian"},
		"tanpa username":   {nil, local, answers(), "username"},
		"tanpa URL":        {valid, "", answers(), "DATABASE_URL"},
		"terlalu pendek":   {valid, local, answers("pendek"), "12 sampai 128"},
		"tidak sama":       {valid, local, answers(secret, secret+"x"), "tidak sama"},
	} {
		t.Run(name, func(t *testing.T) {
			err := run(context.Background(), test.args, test.url, test.read, io.Discard)
			if err == nil || !strings.Contains(err.Error(), test.want) ||
				strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "private") {
				t.Fatalf("got %v, want %q", err, test.want)
			}
		})
	}
}

func TestBootstrapCreatesExactlyOneSupervisor(t *testing.T) {
	url, owner := testutil.NewMigratedDatabase(t)
	const runners = 4
	var outputs [runners]strings.Builder
	results := make(chan error, runners)
	for i := range runners {
		go func() {
			args := []string{"-username", "Pengguna" + string(rune('A'+i)), "-name", "Pengguna Uji", "-email", "a@example.invalid"}
			results <- run(t.Context(), args, url, answers(secret, secret), &outputs[i])
		}()
	}
	created := 0
	for range runners {
		switch err := <-results; {
		case err == nil:
			created++
		case !errors.Is(err, users.ErrAlreadyBootstrapped):
			t.Fatal(err)
		}
	}
	if created != 1 || testutil.Scalar(t, owner, `SELECT count(*) FROM users`) != "1" {
		t.Fatalf("%d bootstrap berhasil", created)
	}
	if got := testutil.Scalar(t, owner, `SELECT concat_ws(',', role, is_active, must_change_password, version) FROM users`); got != "supervisor,t,t,1" {
		t.Fatal(got)
	}
	hash := testutil.Scalar(t, owner, `SELECT password_hash FROM users`)
	if ok, err := auth.VerifyPassword(hash, secret); !ok || err != nil {
		t.Fatalf("password tersimpan tidak cocok: %v", err)
	}
	audit := testutil.Scalar(t, owner, `SELECT string_agg(a::text, '') FROM audit_logs a JOIN users u ON u.id = a.subject_user_id AND a.actor_id IS NULL`)
	if !strings.Contains(audit, "user.bootstrap") || strings.Contains(audit, "argon2id") || strings.Contains(audit, secret) {
		t.Fatalf("audit: %s", audit)
	}
	for i := range outputs {
		if strings.Contains(outputs[i].String(), secret) {
			t.Fatal("password tercetak")
		}
	}
	// Akun nonaktif tetap menutup bootstrap; ini bukan jalur recovery.
	testutil.Exec(t, owner, `UPDATE users SET is_active = false`)
	if err := run(t.Context(), []string{"-username", "lain", "-name", "Lain"}, url, answers(secret, secret), io.Discard); !errors.Is(err, users.ErrAlreadyBootstrapped) {
		t.Fatal(err)
	}
}

func TestFailedAuditRollsBackAccount(t *testing.T) {
	url, owner := testutil.NewMigratedDatabase(t)
	testutil.Exec(t, owner, `ALTER TABLE audit_logs ADD CHECK (action <> 'user.bootstrap')`)
	if err := run(t.Context(), []string{"-username", "pengguna", "-name", "P"}, url, answers(secret, secret), io.Discard); err == nil {
		t.Fatal("audit gagal tetapi bootstrap berhasil")
	}
	if testutil.Scalar(t, owner, `SELECT count(*) FROM users`) != "0" {
		t.Fatal("akun tersimpan tanpa audit")
	}
}
