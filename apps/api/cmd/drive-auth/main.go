// Command drive-auth meminta izin Google Drive pemilik lewat browser, membuat folder
// aplikasi, lalu menyimpan kunci akses ke file privat di luar repository.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// driveScope hanya memberi akses ke file yang dibuat aplikasi ini.
const driveScope = "https://www.googleapis.com/auth/drive.file"

type google struct{ consent, token, api string }

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	if err := run(ctx, os.Args[1:], google{
		consent: "https://accounts.google.com/o/oauth2/v2/auth",
		token:   "https://oauth2.googleapis.com/token",
		api:     "https://www.googleapis.com",
	}, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "FAIL:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, g google, out io.Writer) (err error) {
	flags := flag.NewFlagSet("drive-auth", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	clientPath := flags.String("client", "", "")
	target := flags.String("out", "", "")
	folder := flags.String("folder", "Unggulmart Marketing Workspace", "")
	if flags.Parse(args) != nil || flags.NArg() != 0 || *clientPath == "" || *target == "" {
		return errors.New("pemakaian: drive-auth -client client_secret.json -out FILE [-folder NAMA]")
	}
	raw, err := os.ReadFile(*clientPath)
	if err != nil {
		return err
	}
	var client struct {
		Installed struct {
			ID     string `json:"client_id"`
			Secret string `json:"client_secret"`
		} `json:"installed"`
	}
	if json.Unmarshal(raw, &client) != nil || client.Installed.ID == "" || client.Installed.Secret == "" {
		return errors.New("file -client bukan client OAuth tipe Desktop app")
	}
	if err := outsideRepository(*target); err != nil {
		return err
	}
	// Dibuat sebelum meminta izin agar masalah file diketahui lebih dahulu.
	file, err := os.OpenFile(*target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			_ = os.Remove(*target)
		}
	}()

	verifier := rand.Text() + rand.Text()
	code, redirect, err := consent(ctx, g, client.Installed.ID, verifier, out)
	if err != nil {
		return err
	}
	var token struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		Scope   string `json:"scope"`
	}
	form := url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirect}, "code_verifier": {verifier},
		"client_id": {client.Installed.ID}, "client_secret": {client.Installed.Secret},
	}
	if err := post(ctx, g.token, "application/x-www-form-urlencoded", "", []byte(form.Encode()), &token); err != nil {
		return fmt.Errorf("menukar izin: %w", err)
	}
	if token.Refresh == "" || !slices.Contains(strings.Fields(token.Scope), driveScope) {
		return errors.New("izin Google Drive belum dicentang; jalankan ulang dan setujui aksesnya")
	}
	body, _ := json.Marshal(map[string]string{"name": *folder, "mimeType": "application/vnd.google-apps.folder"})
	var created struct {
		ID string `json:"id"`
	}
	if err := post(ctx, g.api+"/drive/v3/files", "application/json", token.Access, body, &created); err != nil {
		return fmt.Errorf("membuat folder (pastikan Google Drive API sudah aktif): %w", err)
	}
	if created.ID == "" {
		return errors.New("Google tidak mengembalikan ID folder")
	}
	if _, err := fmt.Fprintf(file, "DRIVE_CLIENT_ID=%s\nDRIVE_CLIENT_SECRET=%s\nDRIVE_REFRESH_TOKEN=%s\nDRIVE_FOLDER_ID=%s\n",
		client.Installed.ID, client.Installed.Secret, token.Refresh, created.ID); err != nil {
		return err
	}
	fmt.Fprintf(out, "Berhasil. Folder %q dibuat di Drive dan kunci tersimpan di %s.\nJangan bagikan isi file itu.\n", *folder, *target)
	return nil
}

func outsideRepository(target string) error {
	directory, err := filepath.Abs(filepath.Dir(target))
	if err == nil {
		directory, err = filepath.EvalSymlinks(directory)
	}
	if err != nil {
		return err
	}
	for {
		if _, err := os.Stat(filepath.Join(directory, ".git")); err == nil {
			return errors.New("file -out harus berada di luar repository")
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return nil
		}
		directory = parent
	}
}

// consent menampilkan alamat izin lalu menunggu browser kembali ke alamat lokal.
func consent(ctx context.Context, g google, clientID, verifier string, out io.Writer) (code, redirect string, err error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", "", err
	}
	redirect = "http://" + listener.Addr().String()
	state, challenge := rand.Text(), sha256.Sum256([]byte(verifier))
	type answer struct{ code, problem string }
	answers := make(chan answer, 1)
	server := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(state)) != 1 {
			http.Error(w, "Permintaan tidak dikenal.", http.StatusBadRequest)
			return
		}
		select {
		case answers <- answer{query.Get("code"), query.Get("error")}:
		default:
		}
		_, _ = io.WriteString(w, "Selesai. Kembali ke terminal; halaman ini boleh ditutup.")
	})}
	go func() { _ = server.Serve(listener) }()
	defer func() {
		// Browser sempat menerima halaman penutup.
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = server.Shutdown(ctx)
	}()

	fmt.Fprintf(out, "Buka alamat ini dengan akun Google pemilik Drive:\n\n%s\n\nMenunggu persetujuan…\n", g.consent+"?"+url.Values{
		"client_id": {clientID}, "redirect_uri": {redirect}, "response_type": {"code"}, "scope": {driveScope},
		"access_type": {"offline"}, "prompt": {"consent"}, "state": {state},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])}, "code_challenge_method": {"S256"},
	}.Encode())
	select {
	case <-ctx.Done():
		return "", "", errors.New("dibatalkan atau waktu habis; jalankan ulang")
	case got := <-answers:
		if got.problem != "" || got.code == "" {
			return "", "", errors.New("izin tidak diberikan")
		}
		return got.code, redirect, nil
	}
}

func post(ctx context.Context, address, contentType, bearer string, body []byte, into any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", contentType)
	if bearer != "" {
		request.Header.Set("Authorization", "Bearer "+bearer)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	// Isi respons tidak dicetak karena dapat memuat token.
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("Google menjawab HTTP %d", response.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(into)
}
