package app

import (
	"bytes"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"unggulmart/marketing-workspace/apps/api/internal/auth"
	"unggulmart/marketing-workspace/apps/api/internal/testutil"
)

const testPassword = "frasa sandi pengujian"

type harness struct {
	t      *testing.T
	router http.Handler
	owner  *sql.DB
	logs   *syncBuffer
	origin string
	url    string
}

type syncBuffer struct {
	sync.Mutex
	bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.Lock()
	defer b.Unlock()
	return b.Buffer.Write(p)
}

// client menyimpan cookie dan token CSRF satu browser.
type client struct {
	h      *harness
	cookie string
	csrf   string
}

type reply struct {
	status int
	header http.Header
	body   string
	Data   json.RawMessage
	Error  struct {
		Code   string
		Fields map[string]string
	}
}

func newHarness(t *testing.T, change ...func(map[string]string)) *harness {
	t.Helper()
	url, owner := testutil.NewMigratedDatabase(t)
	values := devEnv()
	values["DATABASE_URL"] = url
	for _, apply := range change {
		apply(values)
	}
	cfg, err := LoadConfig(lookupMap(values))
	if err != nil {
		t.Fatal(err)
	}
	logs := &syncBuffer{}
	router, closePool, err := Open(t.Context(), cfg, NewLogger(logs, cfg.LogLevel))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closePool)
	return &harness{t, router, owner, logs, cfg.AppOrigin, url}
}

func (h *harness) user(username, role string, mustChange bool) string {
	h.t.Helper()
	hash, err := auth.HashPassword(testPassword)
	if err != nil {
		h.t.Fatal(err)
	}
	var id string
	if err := h.owner.QueryRow(`
		INSERT INTO users (id, username, email, display_name, password_hash, role, must_change_password)
		VALUES (gen_random_uuid(), $1, $1 || '@example.invalid', $1, $2, $3, $4) RETURNING id::text`,
		username, hash, role, mustChange).Scan(&id); err != nil {
		h.t.Fatal(err)
	}
	return id
}

func (c *client) do(method, path, body string, headers ...string) reply {
	c.h.t.Helper()
	req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
	req.Header.Set("Origin", c.h.origin)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", c.csrf)
	if c.cookie != "" {
		req.Header.Set("Cookie", c.cookie)
	}
	for i := 0; i < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	c.h.router.ServeHTTP(w, req)
	out := reply{status: w.Code, header: w.Header(), body: w.Body.String()}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out
}

func (c *client) login(identifier, password string) reply {
	c.h.t.Helper()
	body, _ := json.Marshal(map[string]string{"identifier": identifier, "password": password})
	out := c.do("POST", "/auth/login", string(body))
	c.adopt(out)
	return out
}

func (c *client) adopt(out reply) {
	if out.status != 200 {
		return
	}
	c.cookie, _, _ = strings.Cut(out.header.Get("Set-Cookie"), ";")
	var data struct {
		CSRF string `json:"csrf_token"`
	}
	_ = json.Unmarshal(out.Data, &data)
	c.csrf = data.CSRF
}

func (r reply) want(t *testing.T, status int, code string) reply {
	t.Helper()
	if r.status != status || r.Error.Code != code {
		t.Fatalf("got %d %s, want %d %s", r.status, r.body, status, code)
	}
	return r
}

func TestLoginSessionAndCSRF(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.user("Pengguna", "staff", false)
	c := &client{h: h}
	c.do("GET", "/auth/me", "").want(t, 401, "SESSION_INVALID")

	out := c.login("PENGGUNA@example.invalid", testPassword).want(t, 200, "")
	cookie := out.header.Get("Set-Cookie")
	for _, part := range []string{"um_session=", "HttpOnly", "SameSite=Lax", "Path=/", "Max-Age=604800"} {
		if !strings.Contains(cookie, part) {
			t.Fatalf("cookie: %s", cookie)
		}
	}
	token := strings.TrimPrefix(c.cookie, "um_session=")
	if strings.Contains(out.body, token) || strings.Contains(out.body, "argon2id") {
		t.Fatal("token atau hash masuk body")
	}
	if testutil.Scalar(t, h.owner, `SELECT count(*) FROM sessions WHERE token_hash = sha256('`+token+`'::bytea) AND octet_length(csrf_token_hash) = 32`) != "1" {
		t.Fatal("token tidak disimpan sebagai SHA-256")
	}

	// Dua tab: auth/me tidak merotasi token CSRF.
	for range 2 {
		if me := c.do("GET", "/auth/me", "").want(t, 200, ""); !strings.Contains(me.body, `"csrf_token":"`+c.csrf+`"`) || me.header.Get("Cache-Control") != "no-store" {
			t.Fatal(me.body)
		}
	}
	c.do("POST", "/auth/logout", "", "X-CSRF-Token", "").want(t, 403, "INVALID_CSRF")
	c.do("POST", "/auth/logout", "", "X-CSRF-Token", c.csrf+"x").want(t, 403, "INVALID_CSRF")
	c.do("POST", "/auth/logout", "", "Origin", "https://lain.example.invalid").want(t, 403, "INVALID_ORIGIN")
	other := &client{h: h}
	other.login("pengguna", testPassword).want(t, 200, "")
	c.do("POST", "/auth/logout", "", "X-CSRF-Token", other.csrf).want(t, 403, "INVALID_CSRF")

	// Login ulang merotasi sesi browser yang sama, bukan perangkat lain.
	old := *c
	c.login("pengguna", testPassword).want(t, 200, "")
	old.do("GET", "/auth/me", "").want(t, 401, "SESSION_INVALID")
	other.do("GET", "/auth/me", "").want(t, 200, "")

	if out := c.do("POST", "/auth/logout", "").want(t, 204, ""); !strings.Contains(out.header.Get("Set-Cookie"), "Max-Age=0") {
		t.Fatal("cookie tidak dihapus")
	}
	c.do("GET", "/auth/me", "").want(t, 401, "SESSION_INVALID")
	other.do("GET", "/auth/me", "").want(t, 200, "")

	h.logs.Lock()
	defer h.logs.Unlock()
	for _, secret := range []string{testPassword, token, c.csrf, "example.invalid"} {
		if strings.Contains(h.logs.String(), secret) {
			t.Fatal("rahasia masuk log")
		}
	}
}

func TestLoginFailuresAreIndistinguishableAndLimited(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.user("aktif", "staff", false)
	h.user("nonaktif", "staff", false)
	testutil.Exec(t, h.owner, `UPDATE users SET is_active = false WHERE username = 'nonaktif'`)
	c := &client{h: h}
	var bodies []string
	for _, attempt := range [][2]string{{"aktif", "password yang salah"}, {"nonaktif", testPassword}, {"tidak-ada", testPassword}} {
		out := c.login(attempt[0], attempt[1]).want(t, 401, "INVALID_CREDENTIALS")
		bodies = append(bodies, out.body[:strings.Index(out.body, "request_id")])
	}
	if bodies[0] != bodies[1] || bodies[1] != bodies[2] {
		t.Fatal(bodies)
	}
	c.do("POST", "/auth/login", `{"identifier":"","password":""}`).want(t, 422, "VALIDATION_FAILED")
	c.do("POST", "/auth/login", `null`).want(t, 400, "INVALID_JSON")
	c.do("POST", "/auth/login", `{"identifier":"a\u0000b","password":"x"}`).want(t, 400, "INVALID_JSON")

	// Percobaan paralel tidak boleh melewati batas lima.
	h.user("target", "staff", false)
	var wg sync.WaitGroup
	statuses := make(chan int, 12)
	for range 12 {
		wg.Go(func() { statuses <- (&client{h: h}).login("target", "password yang salah").status })
	}
	wg.Wait()
	close(statuses)
	count := map[int]int{}
	for status := range statuses {
		count[status]++
	}
	if count[401] != 5 || count[429] != 7 {
		t.Fatal(count)
	}
	if out := c.login("TARGET", testPassword).want(t, 429, "RATE_LIMITED"); out.header.Get("Retry-After") == "" || out.header.Get("Retry-After") == "0" {
		t.Fatal("Retry-After hilang")
	}
	c.login("aktif", testPassword).want(t, 200, "")

	// Setelah cooldown berakhir, hitungan mulai dari awal.
	testutil.Exec(t, h.owner, `UPDATE auth_rate_limits SET blocked_until = now() - interval '1 second' WHERE blocked_until IS NOT NULL`)
	c.login("target", testPassword).want(t, 200, "")

	// Batas IP berlaku walau identifier selalu berbeda, dan header klien tidak dipercaya.
	limited := false
	for i := range 31 {
		out := c.do("POST", "/auth/login", `{"identifier":"acak`+string(rune('a'+i))+`","password":"x"}`, "X-Real-IP", "192.0.2."+string(rune('1'+i%9)))
		limited = limited || out.status == 429
	}
	if !limited {
		t.Fatal("batas IP tidak berlaku")
	}
}

func TestClientIPNeedsProxySecret(t *testing.T) {
	t.Parallel()
	const secret = "synthetic-proxy-value-0123456789abcdef"
	h := newHarness(t, func(v map[string]string) { v["PROXY_SECRET"] = secret })
	attempt := func(ip, sent string) int {
		return (&client{h: h}).do("POST", "/auth/login", `{"identifier":"x`+rand.Text()+`","password":"x"}`,
			"X-UM-Client-IP", ip, "X-UM-Proxy-Secret", sent).status
	}
	for range 30 {
		attempt("192.0.2.1", secret)
	}
	if attempt("192.0.2.1", secret) != 429 || attempt("192.0.2.2", secret) != 401 {
		t.Fatal("batas IP tidak mengikuti pengunjung")
	}
	// Tanpa rahasia yang benar, header palsu tidak memberi jatah baru.
	limited := false
	for i := range 31 {
		limited = attempt(fmt.Sprintf("198.51.100.%d", i), "salah") == 429
	}
	if !limited {
		t.Fatal("IP palsu dipercaya")
	}
}

func TestSessionExpiry(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.user("pengguna", "staff", false)
	c := &client{h: h}
	c.login("pengguna", testPassword).want(t, 200, "")

	// Aktivitas memperpanjang idle, tetapi tidak melewati batas absolut.
	testutil.Exec(t, h.owner, `UPDATE sessions SET last_seen_at = now() - interval '6 minutes', idle_expires_at = now() + interval '1 minute', expires_at = now() + interval '1 hour'`)
	c.do("GET", "/auth/me", "").want(t, 200, "")
	if testutil.Scalar(t, h.owner, `SELECT idle_expires_at = expires_at AND last_seen_at > now() - interval '1 minute' FROM sessions`) != "true" {
		t.Fatal("idle expiry tidak diperbarui dengan benar")
	}
	testutil.Exec(t, h.owner, `UPDATE sessions SET idle_expires_at = now() - interval '1 second'`)
	c.do("GET", "/auth/me", "").want(t, 401, "SESSION_INVALID")
	testutil.Exec(t, h.owner, `UPDATE sessions SET idle_expires_at = now() - interval '1 second', expires_at = now() - interval '1 second'`)
	c.do("GET", "/auth/me", "").want(t, 401, "SESSION_INVALID")

	c.login("pengguna", testPassword).want(t, 200, "")
	testutil.Exec(t, h.owner, `UPDATE users SET is_active = false`)
	c.do("GET", "/auth/me", "").want(t, 401, "SESSION_INVALID")
}

func TestChangePasswordRotatesEverySession(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.user("pengguna", "staff", true)
	a, b := &client{h: h}, &client{h: h}
	a.login("pengguna", testPassword)
	b.login("pengguna", testPassword)
	const path, next = "/auth/change-password", "frasa sandi yang baru"
	if out := a.do("POST", path, `{"current_password":"salah","new_password":"`+next+`"}`).want(t, 422, "VALIDATION_FAILED"); out.Error.Fields["current_password"] == "" {
		t.Fatal(out.body)
	}
	a.do("POST", path, `{"current_password":"`+testPassword+`","new_password":"lima5"}`).want(t, 422, "VALIDATION_FAILED")
	a.do("POST", path, `{"current_password":"`+testPassword+`","new_password":"`+testPassword+`"}`).want(t, 422, "VALIDATION_FAILED")

	old := *a
	out := a.do("POST", path, `{"current_password":"`+testPassword+`","new_password":"`+next+`"}`).want(t, 200, "")
	a.adopt(out)
	if !strings.Contains(out.body, `"must_change_password":false`) {
		t.Fatal(out.body)
	}
	old.do("GET", "/auth/me", "").want(t, 401, "SESSION_INVALID")
	b.do("GET", "/auth/me", "").want(t, 401, "SESSION_INVALID")
	a.do("GET", "/auth/me", "").want(t, 200, "")
	b.login("pengguna", testPassword).want(t, 401, "INVALID_CREDENTIALS")
	b.login("pengguna", next).want(t, 200, "")
	if audit := testutil.Scalar(t, h.owner, `SELECT a::text FROM audit_logs a`); !strings.Contains(audit, "user.change_password") || strings.Contains(audit, "argon2id") {
		t.Fatal(audit)
	}
	for range 5 {
		b.do("POST", path, `{"current_password":"salah","new_password":"`+testPassword+`"}`).want(t, 422, "VALIDATION_FAILED")
	}
	b.do("POST", path, `{"current_password":"`+next+`","new_password":"`+testPassword+`"}`).want(t, 429, "RATE_LIMITED")
}

func TestPreviewCookieAndHealth(t *testing.T) {
	t.Parallel()
	const token = "synthetic-monitoring-token-0123456789"
	h := newHarness(t, func(v map[string]string) {
		v["APP_ENV"], v["APP_ORIGIN"], v["MONITORING_TOKEN"] = "preview", "https://web.example.invalid", token
	})
	h.user("pengguna", "staff", false)
	c := &client{h: h}
	if cookie := c.login("pengguna", testPassword).header.Get("Set-Cookie"); !strings.HasPrefix(cookie, "__Host-um_session=") || !strings.Contains(cookie, "Secure") || strings.Contains(cookie, "Domain") {
		t.Fatal(cookie)
	}
	for _, test := range []struct {
		path, authorization string
		status              int
	}{{"/healthz", "", 200}, {"/readyz", "", 401}, {"/readyz", "Bearer salah", 401}, {"/readyz", "Bearer " + token, 200}} {
		req := httptest.NewRequest("GET", test.path, nil)
		req.Header.Set("Authorization", test.authorization)
		w := httptest.NewRecorder()
		h.router.ServeHTTP(w, req)
		if w.Code != test.status {
			t.Fatalf("%s: %d %s", test.path, w.Code, w.Body.String())
		}
	}
}

func TestDatabaseDownIsUnavailableNotInternal(t *testing.T) {
	t.Parallel()
	logs := &bytes.Buffer{}
	h := &harness{t: t, router: FromEnvironment(lookupMap(devEnv()), logs), origin: devEnv()["APP_ORIGIN"]}
	out := (&client{h: h}).login("pengguna", testPassword).want(t, 503, "SERVICE_UNAVAILABLE")
	if !strings.Contains(logs.String(), "DATABASE_UNREACHABLE") || strings.Contains(out.body+logs.String(), "synthetic") {
		t.Fatal(logs.String())
	}
}
