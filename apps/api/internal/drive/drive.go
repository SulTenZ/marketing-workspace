// Package drive menyimpan file pekerjaan di Google Drive pemilik lewat HTTP.
package drive

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// MaxRead menjaga respons di bawah batas body Vercel 4,5 MB.
const MaxRead = 4 << 20

const tokenMargin = time.Minute

// Error tidak memuat URL, token, atau isi respons Google.
var (
	ErrNotFound    = errors.New("drive: file tidak ditemukan")
	ErrUnavailable = errors.New("drive: layanan tidak tersedia")
)

// Config adalah rahasia: jangan pernah masuk log atau error.
type Config struct {
	ClientID, ClientSecret, RefreshToken, FolderID string
	// BaseURL kosong berarti Google; selain itu Drive tiruan lokal.
	BaseURL string
}

type Client struct {
	cfg             Config
	http            *http.Client
	tokenURL, base  string
	mu              sync.Mutex
	token           string
	tokenGoodBefore time.Time
}

func New(cfg Config, client *http.Client) *Client {
	c := &Client{cfg: cfg, http: client, tokenURL: "https://oauth2.googleapis.com/token", base: "https://www.googleapis.com"}
	if cfg.BaseURL != "" {
		c.tokenURL, c.base = cfg.BaseURL+"/token", cfg.BaseURL
	}
	return c
}

// StartUpload membuka sesi unggah yang dipakai browser dari origin tersebut.
func (c *Client) StartUpload(ctx context.Context, name, mediaType string, size int64, origin string) (fileID, uploadURL string, err error) {
	// ID dibuat dahulu agar server tidak perlu mempercayai ID dari browser.
	var generated struct {
		IDs []string `json:"ids"`
	}
	if err := c.getJSON(ctx, "/drive/v3/files/generateIds?count=1", &generated); err != nil {
		return "", "", err
	}
	if len(generated.IDs) != 1 || generated.IDs[0] == "" {
		return "", "", fmt.Errorf("%w: ID kosong", ErrUnavailable)
	}
	body, err := json.Marshal(map[string]any{"id": generated.IDs[0], "name": name, "parents": []string{c.cfg.FolderID}})
	if err != nil {
		return "", "", err
	}
	response, err := c.do(ctx, http.MethodPost, "/upload/drive/v3/files?uploadType=resumable", http.Header{
		"Content-Type": {"application/json; charset=UTF-8"}, "Origin": {origin},
		"X-Upload-Content-Type": {mediaType}, "X-Upload-Content-Length": {strconv.FormatInt(size, 10)},
	}, body)
	if err != nil {
		return "", "", err
	}
	defer response.Body.Close()
	session := response.Header.Get("Location")
	if session == "" {
		return "", "", fmt.Errorf("%w: sesi kosong", ErrUnavailable)
	}
	return generated.IDs[0], session, nil
}

func (c *Client) Size(ctx context.Context, fileID string) (int64, error) {
	var file struct {
		Size int64 `json:"size,string"`
	}
	err := c.getJSON(ctx, filePath(fileID)+"?fields=size", &file)
	return file.Size, err
}

// Read mengambil byte from sampai to inklusif, maksimal MaxRead.
func (c *Client) Read(ctx context.Context, fileID string, from, to int64) ([]byte, error) {
	if from < 0 || to < from || to-from >= MaxRead {
		return nil, errors.New("drive: rentang tidak valid")
	}
	response, err := c.do(ctx, http.MethodGet, filePath(fileID)+"?alt=media",
		http.Header{"Range": {fmt.Sprintf("bytes=%d-%d", from, to)}}, nil)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	// 200 berarti Range diabaikan dan isinya bukan potongan yang diminta.
	if response.StatusCode != http.StatusPartialContent {
		return nil, fmt.Errorf("%w: HTTP %d untuk potongan", ErrUnavailable, response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, to-from+1))
	if err != nil {
		return nil, fmt.Errorf("%w: bacaan terputus", ErrUnavailable)
	}
	return data, nil
}

// Share membuat file dapat dilihat siapa pun yang memegang tautannya, tanpa dapat dicari.
func (c *Client) Share(ctx context.Context, fileID string) error {
	response, err := c.do(ctx, http.MethodPost, filePath(fileID)+"/permissions", http.Header{"Content-Type": {"application/json"}},
		[]byte(`{"type":"anyone","role":"reader","allowFileDiscovery":false}`))
	if err != nil {
		return err
	}
	return response.Body.Close()
}

// Delete menghapus permanen; file yang sudah tidak ada dianggap berhasil.
func (c *Client) Delete(ctx context.Context, fileID string) error {
	response, err := c.do(ctx, http.MethodDelete, filePath(fileID), nil, nil)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return response.Body.Close()
}

func (c *Client) FreeBytes(ctx context.Context) (int64, error) {
	var about struct {
		Quota struct {
			Limit int64 `json:"limit,string"`
			Usage int64 `json:"usage,string"`
		} `json:"storageQuota"`
	}
	if err := c.getJSON(ctx, "/drive/v3/about?fields=storageQuota", &about); err != nil {
		return 0, err
	}
	if about.Quota.Limit == 0 { // Google menghilangkan limit bila kapasitas tak terbatas.
		return math.MaxInt64, nil
	}
	return about.Quota.Limit - about.Quota.Usage, nil
}

func filePath(id string) string { return "/drive/v3/files/" + url.PathEscape(id) }

func (c *Client) getJSON(ctx context.Context, path string, into any) error {
	response, err := c.do(ctx, http.MethodGet, path, nil, nil)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(into) != nil {
		return fmt.Errorf("%w: jawaban tidak terbaca", ErrUnavailable)
	}
	return nil
}

// do mengembalikan respons 2xx; pemanggil menutup body-nya.
func (c *Client) do(ctx context.Context, method, path string, header http.Header, body []byte) (*http.Response, error) {
	var stale string
	for {
		token, err := c.accessToken(ctx, stale)
		if err != nil {
			return nil, err
		}
		request, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(body))
		if err != nil {
			return nil, fmt.Errorf("%w: permintaan tidak valid", ErrUnavailable)
		}
		if header != nil {
			request.Header = header.Clone()
		}
		request.Header.Set("Authorization", "Bearer "+token)
		response, err := c.http.Do(request)
		if err != nil {
			return nil, fmt.Errorf("%w: koneksi gagal", ErrUnavailable)
		}
		if response.StatusCode/100 == 2 {
			return response, nil
		}
		_ = response.Body.Close()
		switch {
		case response.StatusCode == http.StatusUnauthorized && stale == "":
			stale = token
		case response.StatusCode == http.StatusNotFound:
			return nil, ErrNotFound
		default:
			return nil, fmt.Errorf("%w: HTTP %d", ErrUnavailable, response.StatusCode)
		}
	}
}

// accessToken memakai token tersimpan kecuali token itu stale. Lock ditahan selama
// permintaan agar panggilan bersamaan berbagi satu pembaruan.
func (c *Client) accessToken(ctx context.Context, stale string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && c.token != stale && time.Now().Before(c.tokenGoodBefore) {
		return c.token, nil
	}
	form := url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {c.cfg.RefreshToken},
		"client_id": {c.cfg.ClientID}, "client_secret": {c.cfg.ClientSecret},
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("%w: permintaan tidak valid", ErrUnavailable)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := c.http.Do(request)
	if err != nil {
		return "", fmt.Errorf("%w: koneksi izin gagal", ErrUnavailable)
	}
	defer response.Body.Close()
	var granted struct {
		Token   string `json:"access_token"`
		Seconds int    `json:"expires_in"`
	}
	if response.StatusCode != http.StatusOK ||
		json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&granted) != nil || granted.Token == "" {
		return "", fmt.Errorf("%w: izin ditolak HTTP %d", ErrUnavailable, response.StatusCode)
	}
	c.token = granted.Token
	c.tokenGoodBefore = time.Now().Add(time.Duration(granted.Seconds)*time.Second - tokenMargin)
	return c.token, nil
}
