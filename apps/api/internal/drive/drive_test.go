package drive_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"unggulmart/marketing-workspace/apps/api/internal/drive"
	"unggulmart/marketing-workspace/apps/api/internal/drive/drivetest"
)

const origin = "http://127.0.0.1:5173"

func open(t *testing.T) (*drive.Client, *drivetest.Server) {
	t.Helper()
	fake := drivetest.New()
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	return drive.New(drivetest.Config(server.URL), &http.Client{Timeout: 2 * time.Second}), fake
}

func put(t *testing.T, url, contentRange string, body []byte) *http.Response {
	t.Helper()
	request, err := http.NewRequest(http.MethodPut, url, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Range", contentRange)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	return response
}

func TestUploadResumesAndReadsExactRange(t *testing.T) {
	client, _ := open(t)
	content := bytes.Repeat([]byte("0123456789abcdef"), 40_000) // 640.000 byte
	total := strconv.Itoa(len(content))
	id, session, err := client.StartUpload(t.Context(), "Video uji.mp4", "video/mp4", int64(len(content)), origin)
	if err != nil || id == "" || session == "" {
		t.Fatalf("StartUpload = %q %q %v", id, session, err)
	}
	if _, err := client.Size(t.Context(), id); !errors.Is(err, drive.ErrNotFound) {
		t.Fatalf("file belum selesai sudah terlihat: %v", err)
	}
	if got := put(t, session, "bytes 0-262143/"+total, content[:262144]); got.StatusCode != 308 || got.Header.Get("Range") != "bytes=0-262143" {
		t.Fatalf("potongan pertama = %d %q", got.StatusCode, got.Header.Get("Range"))
	}
	if got := put(t, session, "bytes */"+total, nil); got.StatusCode != 308 || got.Header.Get("Range") != "bytes=0-262143" {
		t.Fatalf("tanya posisi = %d %q", got.StatusCode, got.Header.Get("Range"))
	}
	if got := put(t, session, "bytes 262144-639999/"+total, content[262144:]); got.StatusCode != 200 {
		t.Fatalf("potongan akhir = %d", got.StatusCode)
	}
	if size, err := client.Size(t.Context(), id); err != nil || size != int64(len(content)) {
		t.Fatalf("Size = %d %v", size, err)
	}
	got, err := client.Read(t.Context(), id, 100, 299_999)
	if err != nil || !bytes.Equal(got, content[100:300_000]) {
		t.Fatalf("Read = %d byte, %v", len(got), err)
	}
	if got, err := client.Read(t.Context(), id, 639_990, 700_000); err != nil || !bytes.Equal(got, content[639_990:]) {
		t.Fatalf("Read melewati akhir = %d byte, %v", len(got), err)
	}
	for _, bad := range [][2]int64{{0, drive.MaxRead}, {-1, 5}, {10, 9}} {
		if _, err := client.Read(t.Context(), id, bad[0], bad[1]); err == nil {
			t.Fatalf("rentang %v diterima", bad)
		}
	}
}

func TestDeleteIsIdempotent(t *testing.T) {
	client, fake := open(t)
	id := fake.Put([]byte("isi"))
	for range 2 {
		if err := client.Delete(t.Context(), id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := client.Read(t.Context(), id, 0, 1); !errors.Is(err, drive.ErrNotFound) {
		t.Fatalf("Read setelah hapus = %v", err)
	}
}

func TestShareOpensOneFileToLinkHolders(t *testing.T) {
	client, fake := open(t)
	id, other := fake.Put([]byte("isi")), fake.Put([]byte("isi"))
	for range 2 {
		if err := client.Share(t.Context(), id); err != nil {
			t.Fatal(err)
		}
	}
	if !fake.Shared(id) || fake.Shared(other) {
		t.Fatalf("terbuka = %v, file lain = %v", fake.Shared(id), fake.Shared(other))
	}
	if err := client.Share(t.Context(), "tidak-ada"); !errors.Is(err, drive.ErrNotFound) {
		t.Fatal(err)
	}
}

func TestTokenIsSharedAndRenewed(t *testing.T) {
	client, fake := open(t)
	id := fake.Put([]byte("isi"))
	var wait sync.WaitGroup
	for range 20 {
		wait.Go(func() {
			if _, err := client.Size(t.Context(), id); err != nil {
				t.Error(err)
			}
		})
	}
	wait.Wait()
	if got := fake.Tokens(); got != 1 {
		t.Fatalf("token dibuat %d kali untuk 20 panggilan", got)
	}
	fake.RevokeToken()
	if _, err := client.Size(t.Context(), id); err != nil || fake.Tokens() != 2 {
		t.Fatalf("setelah 401: %v, token %d", err, fake.Tokens())
	}

	// Token berumur kurang dari 60 detik tidak disimpan.
	client, fake = open(t)
	id = fake.Put([]byte("isi"))
	fake.TokenLife(59)
	for range 2 {
		if _, err := client.Size(t.Context(), id); err != nil {
			t.Fatal(err)
		}
	}
	if got := fake.Tokens(); got != 2 {
		t.Fatalf("token hampir kedaluwarsa dipakai ulang: %d", got)
	}
}

func TestFreeBytes(t *testing.T) {
	client, fake := open(t)
	fake.Quota("1000", "400")
	if got, err := client.FreeBytes(t.Context()); err != nil || got != 600 {
		t.Fatalf("FreeBytes = %d %v", got, err)
	}
	fake.Quota("", "400") // Google menghilangkan limit untuk kapasitas tak terbatas.
	if got, err := client.FreeBytes(t.Context()); err != nil || got < 1<<50 {
		t.Fatalf("tanpa batas = %d %v", got, err)
	}
}

func TestFailuresAreUnavailableAndPrivate(t *testing.T) {
	client, fake := open(t)
	id := fake.Put([]byte("isi"))
	check := func(name string, err error) {
		t.Helper()
		if !errors.Is(err, drive.ErrUnavailable) {
			t.Fatalf("%s: %v", name, err)
		}
		for _, secret := range []string{"rahasia", "akses-", "http"} {
			if strings.Contains(err.Error(), secret) {
				t.Fatalf("%s membocorkan %q: %v", name, secret, err)
			}
		}
	}
	for _, status := range []int{403, 429, 500, 503} {
		fake.Fail(status)
		_, err := client.Read(t.Context(), id, 0, 1)
		check(strconv.Itoa(status), err)
		_, _, err = client.StartUpload(t.Context(), "a.mp4", "video/mp4", 3, origin)
		check("mulai "+strconv.Itoa(status), err)
		check("hapus "+strconv.Itoa(status), client.Delete(t.Context(), id))
	}
	fake.Fail(0)
	fake.RejectRefresh(true)
	fake.RevokeToken()
	_, err := client.Size(t.Context(), id)
	check("izin dicabut", err)
	fake.RejectRefresh(false)

	fake.Delay(300 * time.Millisecond)
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	_, err = client.Size(ctx, id)
	check("timeout", err)
}
