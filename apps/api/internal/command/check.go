package command

import (
	"strings"
	"time"
	"unicode/utf8"
)

// MaxText membatasi komentar dan alasan.
const MaxText = 5000

func CheckText(fields map[string]string, name, value string, min, max int) {
	n := utf8.RuneCountInString(value)
	switch {
	case min > 0 && strings.TrimSpace(value) == "":
		fields[name] = "Wajib diisi."
	case n > max:
		fields[name] = "Terlalu panjang."
	}
}

func CheckVersion(fields map[string]string, version int64) {
	if version < 1 {
		fields["expected_version"] = "Versi data wajib diisi."
	}
}

// ValidDate membatasi tahun agar tanggal selalu dapat disimpan dan ditampilkan ulang.
func ValidDate(value string) bool {
	day, err := time.Parse(time.DateOnly, value)
	return err == nil && day.Year() >= 2000
}

func ParseInstant(fields map[string]string, name string, raw *string) *time.Time {
	if raw == nil {
		return nil
	}
	at, err := time.Parse(time.RFC3339, *raw)
	if err != nil || at.Year() < 2000 || at.Year() > 9998 {
		fields[name] = "Waktu tidak valid."
		return nil
	}
	// Presisi detik: waktu diisi per menit dan dibandingkan kembali saat edit.
	at = at.UTC().Truncate(time.Second)
	return &at
}

// Assign menerapkan field PATCH yang dikirim; null ditolak.
func Assign[T any](fields map[string]string, name string, target *T, value Optional[T]) {
	if !value.Set {
		return
	}
	if value.Value == nil {
		fields[name] = "Wajib diisi."
		return
	}
	*target = *value.Value
}

// Diff hanya menyisakan field yang berubah.
func Diff(before, after map[string]any) (map[string]any, map[string]any) {
	old, next := map[string]any{}, map[string]any{}
	for name, value := range after {
		if before[name] != value {
			old[name], next[name] = before[name], value
		}
	}
	return old, next
}
