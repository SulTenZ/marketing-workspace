package tasks

import (
	"mime"
	"strings"
	"testing"
)

func TestFileRules(t *testing.T) {
	const gb, mb25 = 1_073_741_824, 26_214_400
	for _, test := range []struct {
		kind, name string
		size       int64
		media      string // kosong: ditolak
	}{
		{"content", "a.mp4", gb, "video/mp4"}, {"content", "A.MOV", 1, "video/quicktime"},
		{"content", "a.mp4", gb + 1, ""}, {"content", "a.mp4", 0, ""}, {"content", "a.mp4", -1, ""}, {"content", "a.png", 1, ""},
		{"flyer", "a.PNG", mb25, "image/png"}, {"flyer", "a.jpg", 1, "image/jpeg"}, {"flyer", "a.jpeg", 1, "image/jpeg"}, {"flyer", "a.webp", 1, "image/webp"},
		{"flyer", "a.png", mb25 + 1, ""}, {"flyer", "a.pdf", 1, ""}, {"flyer", "a.svg", 1, ""}, {"flyer", "a.mp4", 1, ""},
		{"document", "a.xlsx", mb25, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
		{"document", "a.docx", 1, "application/vnd.openxmlformats-officedocument.wordprocessingml.document"},
		{"document", "a.pdf", 1, "application/pdf"}, {"document", "a.png", 1, "image/png"}, {"document", "a.jpg", 1, "image/jpeg"}, {"document", "a.webp", 1, "image/webp"},
		{"document", "a.xls", 1, ""}, {"document", "a.doc", 1, ""}, {"document", "a.xlsm", 1, ""}, {"document", "a.html", 1, ""}, {"document", "a.exe", 1, ""}, {"document", "a", 1, ""}, {"document", "a.pdf", mb25 + 1, ""},
		{"other", "a.png", 1, ""}, {"other", "a.pdf", 1, ""}, {"other", "a.mp4", 1, ""},
		{"document", " ", 1, ""}, {"document", strings.Repeat("é", 251) + ".pdf", 1, "application/pdf"}, {"document", strings.Repeat("a", 252) + ".pdf", 1, ""},
	} {
		media, err := checkFile(test.kind, test.name, test.size)
		if media != test.media || (err == nil) != (test.media != "") {
			t.Errorf("%s %.20q %d = %q, %v", test.kind, test.name, test.size, media, err)
		}
	}
}

func TestSniff(t *testing.T) {
	const (
		mp4, mov, png, jpg, webp, pdf = "video/mp4", "video/quicktime", "image/png", "image/jpeg", "image/webp", "application/pdf"
		xlsx                          = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	)
	samples := map[string]string{
		mp4: "\x00\x00\x00\x20ftypisom", mov: "\x00\x00\x00\x14ftypqt  ", png: "\x89PNG\r\n\x1a\n....", jpg: "\xff\xd8\xff\xe0....",
		webp: "RIFF\x10\x00\x00\x00WEBPVP8 ", pdf: "%PDF-1.7\n", xlsx: "PK\x03\x04....",
	}
	for media, head := range samples {
		if !sniff(media, []byte(head)) {
			t.Errorf("%s asli ditolak", media)
		}
		for _, fake := range []string{"", "x", "<html><script>", "MZ\x90\x00", "\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00"} {
			if sniff(media, []byte(fake)) {
				t.Errorf("%s menerima %q", media, fake)
			}
		}
	}
	if !sniff(mov, []byte("\x00\x00\x00\x08wide\x00\x00")) || sniff(mp4, []byte(samples[png])) || sniff(png, []byte(samples[mp4])) {
		t.Error("tanda awal tertukar")
	}
}

func TestContentDisposition(t *testing.T) {
	for _, name := range []string{"rekap.xlsx", "Promo 🎉 Januari.mp4", `kutip "dan\ garis.pdf`, "a\r\nSet-Cookie: x=1.pdf", strings.Repeat("ü", 251) + ".pdf"} {
		header := contentDisposition("attachment", name)
		if strings.ContainsAny(header, "\r\n") {
			t.Fatalf("baris baru lolos: %q", header)
		}
		for _, r := range header {
			if r > 126 {
				t.Fatalf("bukan ASCII: %q", header)
			}
		}
		kind, params, err := mime.ParseMediaType(header)
		if err != nil || kind != "attachment" || params["filename"] != name {
			t.Fatalf("%q → %q %q %v", name, kind, params["filename"], err)
		}
	}
}
