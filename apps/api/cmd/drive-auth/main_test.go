package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeGoogle menerima kode "kode" bila verifier PKCE cocok dengan challenge pada URL izin.
func fakeGoogle(t *testing.T, challenge *string, scope string) google {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		sum := sha256.Sum256([]byte(r.FormValue("code_verifier")))
		if r.FormValue("code") != "kode" || base64.RawURLEncoding.EncodeToString(sum[:]) != *challenge || r.FormValue("client_secret") != "rahasia-klien" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "akses", "refresh_token": "rahasia-refresh", "scope": scope})
	})
	mux.HandleFunc("POST /drive/v3/files", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Header.Get("Authorization") != "Bearer akses" || !strings.Contains(string(body), "Folder Uji") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, `{"id":"folder-1"}`)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return google{consent: "https://accounts.example/auth", token: server.URL + "/token", api: server.URL}
}

func clientFile(t *testing.T) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "client.json")
	if err := os.WriteFile(file, []byte(`{"installed":{"client_id":"klien","client_secret":"rahasia-klien"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

// authorize menjalankan command dan bertindak sebagai browser pemilik.
func authorize(t *testing.T, scope, out string, answer func(consent url.Values) []url.Values) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var challenge string
	g := fakeGoogle(t, &challenge, scope)
	reader, writer := io.Pipe()
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, []string{"-client", clientFile(t), "-out", out, "-folder", "Folder Uji"}, g, writer)
		_ = writer.Close()
	}()
	var printed strings.Builder
	buffer := make([]byte, 4096)
	for answered := false; ; {
		n, err := reader.Read(buffer)
		printed.Write(buffer[:n])
		if i := strings.Index(printed.String(), "https://accounts.example"); i >= 0 && !answered && strings.Contains(printed.String()[i:], "\n") {
			answered = true
			consent, err := url.Parse(strings.Fields(printed.String()[i:])[0])
			if err != nil {
				t.Fatal(err)
			}
			query := consent.Query()
			challenge = query.Get("code_challenge")
			for _, reply := range answer(query) {
				res, err := http.Get(query.Get("redirect_uri") + "?" + reply.Encode())
				if err != nil {
					t.Fatal(err)
				}
				_ = res.Body.Close()
			}
		}
		if err != nil {
			return printed.String(), <-done
		}
	}
}

func TestAuthorizeWritesPrivateFile(t *testing.T) {
	out := filepath.Join(t.TempDir(), "drive.env")
	printed, err := authorize(t, driveScope, out, func(consent url.Values) []url.Values {
		for name, want := range map[string]string{"scope": driveScope, "access_type": "offline", "code_challenge_method": "S256", "client_id": "klien"} {
			if consent.Get(name) != want {
				t.Errorf("%s = %q", name, consent.Get(name))
			}
		}
		if !strings.HasPrefix(consent.Get("redirect_uri"), "http://127.0.0.1:") {
			t.Error(consent.Get("redirect_uri"))
		}
		// Jawaban dengan state palsu diabaikan, bukan menghentikan proses.
		return []url.Values{{"code": {"jahat"}, "state": {"palsu"}}, {"code": {"kode"}, "state": {consent.Get("state")}}}
	})
	if err != nil {
		t.Fatal(err)
	}
	body, _ := os.ReadFile(out)
	want := "DRIVE_CLIENT_ID=klien\nDRIVE_CLIENT_SECRET=rahasia-klien\nDRIVE_REFRESH_TOKEN=rahasia-refresh\nDRIVE_FOLDER_ID=folder-1\n"
	if string(body) != want {
		t.Fatal(string(body))
	}
	if info, _ := os.Stat(out); info.Mode().Perm() != 0o600 {
		t.Fatal(info.Mode())
	}
	if strings.Contains(printed, "rahasia") || strings.Contains(printed, "akses\"") {
		t.Fatal("rahasia tercetak")
	}
}

func TestAuthorizeFailuresLeaveNoFile(t *testing.T) {
	for name, test := range map[string]struct {
		scope string
		reply url.Values
	}{
		"ditolak pemilik":    {driveScope, url.Values{"error": {"access_denied"}}},
		"izin Drive dicabut": {"openid", url.Values{"code": {"kode"}}},
		"kode tidak berlaku": {driveScope, url.Values{"code": {"basi"}}},
	} {
		out := filepath.Join(t.TempDir(), "drive.env")
		_, err := authorize(t, test.scope, out, func(consent url.Values) []url.Values {
			test.reply.Set("state", consent.Get("state"))
			return []url.Values{test.reply}
		})
		if err == nil {
			t.Errorf("%s: harus gagal", name)
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Errorf("%s: file tertinggal", name)
		}
	}
}

func TestRefusesUnsafeOutput(t *testing.T) {
	existing := filepath.Join(t.TempDir(), "ada")
	if err := os.WriteFile(existing, []byte("lama"), 0o600); err != nil {
		t.Fatal(err)
	}
	here, _ := os.Getwd()
	inside := filepath.Join(t.TempDir(), "repo")
	if err := os.Symlink(here, inside); err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{"", "drive.env", filepath.Join(inside, "drive.env"), existing} {
		if err := run(t.Context(), []string{"-client", clientFile(t), "-out", out}, google{}, io.Discard); err == nil {
			t.Errorf("%q harus ditolak", out)
		}
	}
	if body, _ := os.ReadFile(existing); string(body) != "lama" {
		t.Fatal("file lama tertimpa")
	}
}
