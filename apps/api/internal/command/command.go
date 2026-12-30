// Package command membaca mutasi HTTP yang idempotent dan dipakai bersama antar-domain.
package command

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"uuid"

	"github.com/go-chi/chi/v5"

	"unggulmart/marketing-workspace/apps/api/internal/auth"
	"unggulmart/marketing-workspace/apps/api/internal/platform/httpx"
)

// Command adalah identitas satu aksi. Payload hanya masuk fingerprint HMAC.
type Command struct {
	Actor   *auth.Session
	Key     string
	Route   string
	Payload any
}

// Read membaca body beserta Idempotency-Key; false berarti error sudah dikirim.
// input nil berarti aksi tanpa body.
func Read(w http.ResponseWriter, r *http.Request, input any) (Command, bool) {
	key := r.Header.Get("Idempotency-Key")
	if !ValidUUID(key) {
		httpx.Fail(w, r, httpx.Invalid(map[string]string{"Idempotency-Key": "Header wajib berupa UUID."}))
		return Command{}, false
	}
	if input != nil {
		if code := httpx.DecodeJSON(w, r, input); code != "" {
			httpx.WriteError(w, r, code)
			return Command{}, false
		}
	}
	return Command{Actor: auth.Current(r.Context()), Key: key, Route: r.Method + " " + r.URL.Path, Payload: input}, true
}

func (c Command) Fingerprint(secret []byte) ([]byte, error) {
	payload, err := json.Marshal(c.Payload)
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(c.Route + "\n"))
	mac.Write(payload)
	return mac.Sum(nil), nil
}

// PathID membaca UUID dari path; false berarti 404 sudah dikirim.
func PathID(w http.ResponseWriter, r *http.Request, name string) (string, bool) {
	id := chi.URLParam(r, name)
	if !ValidUUID(id) {
		httpx.WriteError(w, r, httpx.NotFound)
		return "", false
	}
	return id, true
}

// ValidUUID hanya menerima bentuk 36 karakter agar cocok dengan kontrak.
func ValidUUID(value string) bool {
	_, err := uuid.Parse(value)
	return err == nil && len(value) == 36
}

func Respond(w http.ResponseWriter, r *http.Request, status int, data any, err error) {
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.WriteData(w, status, data)
}

// Optional membedakan field yang tidak dikirim dari null.
type Optional[T any] struct {
	Set   bool
	Value *T
}

func (o *Optional[T]) UnmarshalJSON(raw []byte) error {
	o.Set = true
	return json.Unmarshal(raw, &o.Value)
}
