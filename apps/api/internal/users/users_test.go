package users

import (
	"strings"
	"testing"
)

func TestProfileValidation(t *testing.T) {
	valid := Profile{Username: "pengguna", DisplayName: "Pengguna Uji", Email: "pengguna@example.invalid"}
	for name, test := range map[string]struct {
		change func(*Profile)
		want   error
	}{
		"valid":               {func(*Profile) {}, nil},
		"tanpa email":         {func(p *Profile) { p.Email = "" }, nil},
		"username kosong":     {func(p *Profile) { p.Username = "" }, ErrUsername},
		"username email":      {func(p *Profile) { p.Username = "a@b" }, ErrUsername},
		"username spasi":      {func(p *Profile) { p.Username = "a b" }, ErrUsername},
		"username panjang":    {func(p *Profile) { p.Username = strings.Repeat("a", 65) }, ErrUsername},
		"nama spasi":          {func(p *Profile) { p.DisplayName = "  " }, ErrDisplayName},
		"nama panjang":        {func(p *Profile) { p.DisplayName = strings.Repeat("é", 101) }, ErrDisplayName},
		"email rusak":         {func(p *Profile) { p.Email = "pengguna" }, ErrEmail},
		"email dengan nama":   {func(p *Profile) { p.Email = "Nama <a@example.invalid>" }, ErrEmail},
		"username utf8 rusak": {func(p *Profile) { p.Username = "a\xff" }, ErrUsername},
	} {
		profile := valid
		test.change(&profile)
		if err := profile.Validate(); err != test.want {
			t.Errorf("%s: got %v, want %v", name, err, test.want)
		}
	}
}
