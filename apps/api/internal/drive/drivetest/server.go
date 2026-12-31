// Package drivetest meniru bagian Google Drive yang dipakai aplikasi, di memori.
package drivetest

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"unggulmart/marketing-workspace/apps/api/internal/drive"
)

type file struct {
	data   []byte
	size   int64
	ready  bool
	shared bool
	origin string
}

type Server struct {
	mu            sync.Mutex
	mux           *http.ServeMux
	files         map[string]*file
	next          int
	tokens        int
	valid         map[string]bool // Google membiarkan beberapa token akses berlaku bersamaan.
	life          int
	status        int
	delay         time.Duration
	rejectRefresh bool
	limit, usage  string
}

func Config(baseURL string) drive.Config {
	return drive.Config{ClientID: "klien", ClientSecret: "rahasia-klien", RefreshToken: "rahasia-refresh", FolderID: "folder", BaseURL: baseURL}
}

func New() *Server {
	s := &Server{mux: http.NewServeMux(), files: map[string]*file{}, valid: map[string]bool{}, life: 3600, limit: "5497558138880", usage: "0"}
	s.mux.HandleFunc("POST /token", s.grant)
	s.mux.HandleFunc("GET /drive/v3/files/generateIds", s.private(s.generate))
	s.mux.HandleFunc("GET /drive/v3/about", s.private(s.about))
	s.mux.HandleFunc("GET /drive/v3/files/{id}", s.private(s.get))
	s.mux.HandleFunc("DELETE /drive/v3/files/{id}", s.private(s.remove))
	s.mux.HandleFunc("POST /drive/v3/files/{id}/permissions", s.private(s.share))
	s.mux.HandleFunc("POST /upload/drive/v3/files", s.private(s.start))
	s.mux.HandleFunc("/session/{id}", s.upload)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

func (s *Server) set(change func()) { s.mu.Lock(); defer s.mu.Unlock(); change() }

// Fail membuat semua panggilan API menjawab status ini; 0 memulihkan.
func (s *Server) Fail(status int)            { s.set(func() { s.status = status }) }
func (s *Server) Delay(delay time.Duration)  { s.set(func() { s.delay = delay }) }
func (s *Server) TokenLife(seconds int)      { s.set(func() { s.life = seconds }) }
func (s *Server) RevokeToken()               { s.set(func() { clear(s.valid) }) }
func (s *Server) RejectRefresh(reject bool)  { s.set(func() { s.rejectRefresh = reject }) }
func (s *Server) Quota(limit, usage string)  { s.set(func() { s.limit, s.usage = limit, usage }) }
func (s *Server) Tokens() (count int)        { s.set(func() { count = s.tokens }); return }
func (s *Server) Has(id string) (found bool) { s.set(func() { found = s.files[id] != nil }); return }

// Shared menyatakan file dapat dilihat siapa pun yang memegang tautannya.
func (s *Server) Shared(id string) (shared bool) {
	s.set(func() { shared = s.files[id] != nil && s.files[id].shared })
	return
}

// Put menyimpan file jadi dan mengembalikan ID-nya.
func (s *Server) Put(data []byte) (id string) {
	s.set(func() { id = s.newID(); s.files[id] = &file{data: data, size: int64(len(data)), ready: true} })
	return
}

func (s *Server) newID() string { s.next++; return fmt.Sprintf("drive-%d", s.next) }

func (s *Server) grant(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rejectRefresh || r.FormValue("refresh_token") != "rahasia-refresh" || r.FormValue("client_secret") != "rahasia-klien" {
		http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
		return
	}
	s.tokens++
	token := fmt.Sprintf("akses-%d", s.tokens)
	s.valid[token] = true
	reply(w, map[string]any{"access_token": token, "expires_in": s.life})
}

func (s *Server) private(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var delay time.Duration
		s.set(func() { delay = s.delay })
		time.Sleep(delay)
		s.mu.Lock()
		defer s.mu.Unlock()
		switch {
		case !s.valid[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]:
			http.Error(w, "token rahasia ditolak", http.StatusUnauthorized)
		case s.status != 0:
			http.Error(w, "gangguan rahasia", s.status)
		default:
			next(w, r)
		}
	}
}

func (s *Server) generate(w http.ResponseWriter, _ *http.Request) {
	reply(w, map[string]any{"ids": []string{s.newID()}})
}

func (s *Server) about(w http.ResponseWriter, _ *http.Request) {
	quota := map[string]string{"usage": s.usage}
	if s.limit != "" {
		quota["limit"] = s.limit
	}
	reply(w, map[string]any{"storageQuota": quota})
}

func (s *Server) get(w http.ResponseWriter, r *http.Request) {
	f := s.files[r.PathValue("id")]
	if f == nil || !f.ready {
		http.Error(w, "tidak ada", http.StatusNotFound)
		return
	}
	if r.URL.Query().Get("alt") != "media" {
		reply(w, map[string]string{"size": strconv.Itoa(len(f.data))})
		return
	}
	var from, to int
	if _, err := fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-%d", &from, &to); err != nil {
		_, _ = w.Write(f.data)
		return
	}
	if from >= len(f.data) {
		http.Error(w, "di luar file", http.StatusRequestedRangeNotSatisfiable)
		return
	}
	to = min(to, len(f.data)-1)
	w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", from, to, len(f.data)))
	w.WriteHeader(http.StatusPartialContent)
	_, _ = w.Write(f.data[from : to+1])
}

func (s *Server) remove(w http.ResponseWriter, r *http.Request) {
	if s.files[r.PathValue("id")] == nil {
		http.Error(w, "tidak ada", http.StatusNotFound)
		return
	}
	delete(s.files, r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) share(w http.ResponseWriter, r *http.Request) {
	f := s.files[r.PathValue("id")]
	if f == nil || !f.ready {
		http.Error(w, "tidak ada", http.StatusNotFound)
		return
	}
	var access struct {
		Type string `json:"type"`
		Role string `json:"role"`
		Find *bool  `json:"allowFileDiscovery"`
	}
	if json.NewDecoder(r.Body).Decode(&access) != nil || access.Type != "anyone" || access.Role != "reader" || access.Find == nil || *access.Find {
		http.Error(w, "izin terlalu luas", http.StatusBadRequest)
		return
	}
	f.shared = true
	reply(w, map[string]string{"id": "anyoneWithLink"})
}

func (s *Server) start(w http.ResponseWriter, r *http.Request) {
	var meta struct {
		ID      string   `json:"id"`
		Parents []string `json:"parents"`
	}
	size, err := strconv.ParseInt(r.Header.Get("X-Upload-Content-Length"), 10, 64)
	if json.NewDecoder(r.Body).Decode(&meta) != nil || err != nil || meta.ID == "" || len(meta.Parents) != 1 || meta.Parents[0] != "folder" {
		http.Error(w, "metadata salah", http.StatusBadRequest)
		return
	}
	s.files[meta.ID] = &file{size: size, origin: r.Header.Get("Origin")}
	w.Header().Set("Location", "http://"+r.Host+"/session/"+meta.ID)
}

// upload meniru sesi resumable: 308 dengan Range sampai seluruh byte diterima.
func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.files[r.PathValue("id")]
	if f == nil {
		http.Error(w, "sesi tidak ada", http.StatusNotFound)
		return
	}
	w.Header().Set("Access-Control-Allow-Origin", f.origin)
	w.Header().Set("Access-Control-Expose-Headers", "Range")
	if r.Method == http.MethodOptions {
		w.Header().Set("Access-Control-Allow-Methods", "PUT")
		w.Header().Set("Access-Control-Allow-Headers", "content-range, content-type")
		return
	}
	position, total, ok := strings.Cut(strings.TrimPrefix(r.Header.Get("Content-Range"), "bytes "), "/")
	if r.Method != http.MethodPut || !ok || total != strconv.FormatInt(f.size, 10) {
		http.Error(w, "Content-Range salah", http.StatusBadRequest)
		return
	}
	if position != "*" && !f.ready {
		var from, to int
		_, err := fmt.Sscanf(position, "%d-%d", &from, &to)
		last := int64(to)+1 == f.size
		if err != nil || from != len(f.data) || to-from+1 != len(body) || (!last && len(body)%(256<<10) != 0) {
			http.Error(w, "potongan salah", http.StatusBadRequest)
			return
		}
		f.data = append(f.data, body...)
		f.ready = last
	}
	if f.ready {
		reply(w, map[string]string{"id": r.PathValue("id")})
		return
	}
	if len(f.data) > 0 {
		w.Header().Set("Range", fmt.Sprintf("bytes=0-%d", len(f.data)-1))
	}
	w.WriteHeader(http.StatusPermanentRedirect)
}

func reply(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}
