package httpx

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"time"
	"uuid"
)

// Page adalah halaman berurutan created_at + id. Nilai awal At dan ID dipilih
// pemanggil lewat After agar query yang sama melayani halaman pertama.
type Page struct {
	Limit int
	At    *time.Time
	ID    *string
}

// ParsePage membaca limit dan cursor opaque.
func ParsePage(query url.Values) (Page, error) {
	page := Page{Limit: 25}
	if query.Has("limit") {
		n, err := strconv.Atoi(query.Get("limit"))
		if err != nil || n < 1 || n > 100 {
			return page, InvalidQuery
		}
		page.Limit = n
	}
	if query.Has("cursor") {
		raw, err := base64.RawURLEncoding.DecodeString(query.Get("cursor"))
		var cursor cursor
		if err != nil || json.Unmarshal(raw, &cursor) != nil || cursor.At.IsZero() {
			return page, InvalidQuery
		}
		if _, err := uuid.Parse(cursor.ID); err != nil {
			return page, InvalidQuery
		}
		page.At, page.ID = &cursor.At, &cursor.ID
	}
	return page, nil
}

type cursor struct {
	At time.Time `json:"a"`
	ID string    `json:"i"`
}

// WritePage menerima maksimal Limit+1 baris; baris ekstra menandakan masih ada data.
func WritePage[T any](w http.ResponseWriter, page Page, rows []T, key func(T) (time.Time, string)) {
	var next *string
	if len(rows) > page.Limit {
		rows = rows[:page.Limit]
		at, id := key(rows[len(rows)-1])
		raw, _ := json.Marshal(cursor{at, id})
		value := base64.RawURLEncoding.EncodeToString(raw)
		next = &value
	}
	if rows == nil {
		rows = []T{}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"data": rows, "page": map[string]any{"next_cursor": next, "has_more": next != nil},
	})
}
