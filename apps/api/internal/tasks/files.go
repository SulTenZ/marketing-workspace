package tasks

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"

	"unggulmart/marketing-workspace/apps/api/internal/command"
	"unggulmart/marketing-workspace/apps/api/internal/drive"
	"unggulmart/marketing-workspace/apps/api/internal/platform/httpx"
)

const (
	maxFiles     = 10
	maxFileName  = 255
	maxVideo     = 1 << 30
	maxFile      = 25 << 20
	driveReserve = 1 << 30 // ruang yang disisakan untuk pemilik Drive
	sniffBytes   = 4096
)

var (
	videoTypes = map[string]string{".mp4": "video/mp4", ".mov": "video/quicktime"}
	imageTypes = map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".webp": "image/webp"}
	paperTypes = map[string]string{
		".pdf":  "application/pdf",
		".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	}
)

// checkFile menentukan tipe media dari ekstensi; tipe dari browser tidak dipercaya.
func checkFile(kind, name string, size int64) (string, error) {
	fields := map[string]string{}
	command.CheckText(fields, "name", name, 1, maxFileName)
	extension, limit := strings.ToLower(path.Ext(name)), int64(maxFile)
	media, message := "", ""
	switch kind {
	case "content":
		media, message, limit = videoTypes[extension], "Konten hanya menerima video MP4 atau MOV.", maxVideo
	case "flyer":
		media, message = imageTypes[extension], "Flyer hanya menerima gambar PNG, JPG, atau WebP."
	case "document":
		media, message = paperTypes[extension], "Dokumen hanya menerima XLSX, DOCX, PDF, PNG, JPG, atau WebP."
		if media == "" {
			media = imageTypes[extension]
		}
	default:
		message = "Tugas bertipe Lainnya tidak menerima file."
	}
	if media == "" && fields["name"] == "" {
		fields["name"] = message
	}
	switch {
	case size < 1:
		fields["size"] = "File kosong."
	case size > limit && kind == "content":
		fields["size"] = "Ukuran video maksimal 1 GB."
	case size > limit:
		fields["size"] = "Ukuran file maksimal 25 MB."
	}
	if err := httpx.Invalid(fields); err != nil {
		return "", err
	}
	return media, nil
}

func isVideo(media string) bool { return strings.HasPrefix(media, "video/") }

// sniff mencocokkan tanda awal isi file dengan tipe yang diklaim namanya.
func sniff(media string, head []byte) bool {
	box := ""
	if len(head) >= 8 {
		box = string(head[4:8])
	}
	switch media {
	case "video/mp4":
		return box == "ftyp"
	case "video/quicktime": // MOV lama tidak selalu diawali ftyp.
		return slices.Contains([]string{"ftyp", "moov", "mdat", "wide", "free", "skip"}, box)
	case "image/png":
		return bytes.HasPrefix(head, []byte("\x89PNG\r\n\x1a\n"))
	case "image/jpeg":
		return bytes.HasPrefix(head, []byte("\xff\xd8\xff"))
	case "image/webp":
		return bytes.HasPrefix(head, []byte("RIFF")) && len(head) >= 12 && string(head[8:12]) == "WEBP"
	case "application/pdf":
		return bytes.HasPrefix(head, []byte("%PDF-"))
	default: // XLSX dan DOCX adalah arsip ZIP.
		return bytes.HasPrefix(head, []byte("PK\x03\x04"))
	}
}

func contentDisposition(kind, name string) string {
	plain := strings.Map(func(r rune) rune {
		if r > unicode.MaxASCII || unicode.IsControl(r) || strings.ContainsRune(`"\/%`, r) {
			return '_'
		}
		return r
	}, name)
	var encoded strings.Builder
	for _, b := range []byte(name) {
		if b < utf8.RuneSelf && (unicode.IsLetter(rune(b)) || unicode.IsDigit(rune(b)) || strings.IndexByte("-._~", b) >= 0) {
			encoded.WriteByte(b)
		} else {
			fmt.Fprintf(&encoded, "%%%02X", b)
		}
	}
	return fmt.Sprintf(`%s; filename="%s"; filename*=UTF-8''%s`, kind, plain, encoded.String())
}

// Upload adalah sesi yang dipakai browser mengirim isi file langsung ke Drive.
type Upload struct {
	FileID    string `json:"file_id"`
	UploadURL string `json:"upload_url"`
	MediaType string `json:"media_type"`
}

type storedFile struct {
	uploader, name, media, driveID, status string
	size                                   int64
	gone                                   bool
}

func readFile(ctx context.Context, q querier, taskID, fileID, lock string) (f storedFile, err error) {
	rows, _ := q.Query(ctx, `SELECT uploaded_by::text, name, media_type, drive_id, status, size, removed_at IS NOT NULL OR expired_at IS NOT NULL
		FROM task_files WHERE id = $1 AND task_id = $2`+lock, fileID, taskID)
	f, err = pgx.CollectExactlyOneRow(rows, func(row pgx.CollectableRow) (f storedFile, err error) {
		err = row.Scan(&f.uploader, &f.name, &f.media, &f.driveID, &f.status, &f.size, &f.gone)
		return f, err
	})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && f.gone) {
		return f, httpx.NotFound
	}
	return f, err
}

// activeFiles adalah file yang masih dapat dibuka.
func activeFiles(t *Task) []File {
	return slices.DeleteFunc(slices.Clone(t.Files), func(f File) bool { return f.RemovedAt != nil })
}

// uploadable mengizinkan unggahan hanya dari pembuat dan PIC selama tugas dapat diubah.
func uploadable(actor viewer, t *Task) error {
	if !actor.owns(&t.Summary) {
		return httpx.Forbidden
	}
	return actor.permits(&t.Summary, Edit)
}

func checkCount(t *Task) error {
	if t.Kind != "content" && len(activeFiles(t)) >= maxFiles {
		return httpx.Invalid(map[string]string{"file": fmt.Sprintf("Maksimal %d file per tugas.", maxFiles)})
	}
	return nil
}

// StartFile membuka sesi unggah. File baru tampil setelah FinishFile.
func (s *Service) StartFile(ctx context.Context, actor viewer, id, name string, size int64) (Upload, error) {
	t, err := readTask(ctx, s.pool, actor, id)
	if err != nil {
		return Upload{}, err
	}
	if err := uploadable(actor, &t); err != nil {
		return Upload{}, err
	}
	media, err := checkFile(t.Kind, name, size)
	if err != nil {
		return Upload{}, err
	}
	if err := checkCount(&t); err != nil {
		return Upload{}, err
	}
	if s.drive == nil {
		return Upload{}, storageError(drive.ErrUnavailable)
	}
	free, err := s.drive.FreeBytes(ctx)
	if err != nil {
		return Upload{}, storageError(err)
	}
	if free-driveReserve < size {
		return Upload{}, httpx.StorageFull
	}
	driveID, session, err := s.drive.StartUpload(ctx, name, media, size, s.origin)
	if err != nil {
		return Upload{}, storageError(err)
	}
	fileID := uuid.New().String()
	_, err = s.pool.Exec(ctx, `INSERT INTO task_files (id, task_id, uploaded_by, name, media_type, size, drive_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, fileID, id, actor.id, name, media, size, driveID)
	return Upload{fileID, session, media}, err
}

// FinishFile memeriksa isi yang sampai di Drive lalu menampilkan file pada tugas.
func (s *Service) FinishFile(ctx context.Context, cmd command.Command, actor viewer, id, fileID string) (Task, error) {
	t, err := readTask(ctx, s.pool, actor, id)
	if err != nil {
		return Task{}, err
	}
	f, err := readFile(ctx, s.pool, id, fileID, "")
	if err != nil {
		return Task{}, err
	}
	if !actor.owns(&t.Summary) {
		return Task{}, httpx.Forbidden
	}
	if f.status == "ready" {
		return t, nil
	}
	if err := uploadable(actor, &t); err != nil {
		return Task{}, err
	}
	if err := s.verify(ctx, fileID, f); err != nil {
		return Task{}, err
	}
	if isVideo(f.media) {
		if err := s.drive.Share(ctx, f.driveID); err != nil {
			return Task{}, storageError(err)
		}
	}
	return run(ctx, s, cmd, readChanged, onTask(ctx, id, guard{action: Edit, revises: true}, func(tx pgx.Tx, actor viewer, t *Task) (entry, error) {
		if err := uploadable(actor, t); err != nil {
			return entry{}, err
		}
		f, err := readFile(ctx, tx, id, fileID, " FOR UPDATE")
		if err != nil {
			return entry{}, err
		}
		if f.status == "ready" {
			return entry{}, nil
		}
		// Tipe atau jumlah dapat berubah selama unggahan berjalan.
		if _, err := checkFile(t.Kind, f.name, f.size); err != nil {
			return entry{}, err
		}
		if err := checkCount(t); err != nil {
			return entry{}, err
		}
		if t.Kind == "content" {
			if _, err := tx.Exec(ctx, `UPDATE task_files SET removed_at = now() WHERE task_id = $1 AND status = 'ready' AND removed_at IS NULL`, id); err != nil {
				return entry{}, err
			}
		}
		_, err = tx.Exec(ctx, `UPDATE task_files SET status = 'ready', ready_at = now() WHERE id = $1`, fileID)
		change := entry{action: "file.add", after: map[string]any{"name": f.name}}
		if replaced := activeFiles(t); t.Kind == "content" && len(replaced) > 0 {
			change.before = map[string]any{"name": replaced[0].Name}
		}
		return change, err
	}))
}

// verify menolak isi yang tidak cocok dan melepasnya agar dibersihkan dari Drive.
func (s *Service) verify(ctx context.Context, fileID string, f storedFile) error {
	if s.drive == nil {
		return storageError(drive.ErrUnavailable)
	}
	size, err := s.drive.Size(ctx, f.driveID)
	if errors.Is(err, drive.ErrNotFound) {
		return httpx.Invalid(map[string]string{"file": "Unggahan belum selesai. Coba lagi."})
	}
	if err != nil {
		return storageError(err)
	}
	head := []byte{}
	if size == f.size {
		if head, err = s.drive.Read(ctx, f.driveID, 0, sniffBytes-1); err != nil {
			return storageError(err)
		}
	}
	if size == f.size && sniff(f.media, head) {
		return nil
	}
	if _, err := s.pool.Exec(ctx, `UPDATE task_files SET removed_at = now() WHERE id = $1 AND status = 'pending'`, fileID); err != nil {
		return err
	}
	return httpx.Invalid(map[string]string{"file": "Isi file tidak cocok dengan jenisnya atau rusak. Pilih file lain."})
}

func (s *Service) DeleteFile(ctx context.Context, cmd command.Command, id, fileID string, version int64, override string) (Task, error) {
	return s.change(ctx, cmd, id, guard{action: Edit, version: version, override: override, revises: true}, nil,
		func(tx pgx.Tx, _ viewer, _ *Task) (entry, error) {
			f, err := readFile(ctx, tx, id, fileID, " FOR UPDATE")
			if err == nil && f.status != "ready" {
				err = httpx.NotFound
			}
			if err != nil {
				return entry{}, err
			}
			_, err = tx.Exec(ctx, `UPDATE task_files SET removed_at = now() WHERE id = $1`, fileID)
			return entry{action: "file.delete", before: map[string]any{"name": f.name}}, err
		})
}

// PurgeFiles menandai video kedaluwarsa dan unggahan yang ditinggalkan, lalu menghapus
// paling banyak limit file dari Drive. Aman diulang; kegagalan dicoba lagi berikutnya.
func (s *Service) PurgeFiles(ctx context.Context, limit int) (int, error) {
	if s.drive == nil {
		return 0, storageError(drive.ErrUnavailable)
	}
	if _, err := s.pool.Exec(ctx, `UPDATE task_files SET removed_at = now()
		WHERE status = 'pending' AND removed_at IS NULL AND created_at < now() - interval '24 hours'`); err != nil {
		return 0, err
	}
	// Task dikunci agar reopen atau restore yang bersamaan membatalkan penghapusan.
	if _, err := s.pool.Exec(ctx, `
		WITH due AS (
			SELECT f.id FROM task_files f JOIN tasks t ON t.id = f.task_id
			WHERE f.status = 'ready' AND f.media_type LIKE 'video/%' AND f.removed_at IS NULL AND f.expired_at IS NULL
				AND (t.completed_at < now() - interval '7 days' OR t.archived_at < now() - interval '7 days')
			FOR UPDATE)
		UPDATE task_files SET expired_at = now() FROM due WHERE task_files.id = due.id`); err != nil {
		return 0, err
	}
	rows, _ := s.pool.Query(ctx, `SELECT id::text, drive_id FROM task_files
		WHERE purged_at IS NULL AND (removed_at IS NOT NULL OR expired_at IS NOT NULL) ORDER BY created_at LIMIT $1`, limit)
	targets, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct{ ID, DriveID string }])
	if err != nil {
		return 0, err
	}
	purged := 0
	var failed error
	for _, target := range targets {
		if err := s.drive.Delete(ctx, target.DriveID); err != nil {
			failed = storageError(err)
			continue
		}
		if _, err := s.pool.Exec(ctx, `UPDATE task_files SET purged_at = now() WHERE id = $1`, target.ID); err != nil {
			return purged, err
		}
		purged++
	}
	return purged, failed
}

func storageError(err error) error {
	if errors.Is(err, drive.ErrNotFound) {
		return httpx.NotFound
	}
	return &httpx.Problem{Code: httpx.FileStorageUnavailable, Cause: err.Error()}
}

func (s *Service) handleStartFile(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name string `json:"name"`
		Size int64  `json:"size"`
	}
	id, _, ok := target(w, r, &input)
	if !ok {
		return
	}
	upload, err := s.StartFile(r.Context(), reader(r), id, input.Name, input.Size)
	command.Respond(w, r, http.StatusCreated, upload, err)
}

func (s *Service) handleFinishFile(w http.ResponseWriter, r *http.Request) {
	var input struct{}
	id, cmd, ok := target(w, r, &input)
	if !ok {
		return
	}
	fileID, ok := command.PathID(w, r, "file_id")
	if !ok {
		return
	}
	task, err := s.FinishFile(r.Context(), cmd, reader(r), id, fileID)
	command.Respond(w, r, http.StatusOK, task, err)
}

// handleContent mengirim satu potongan; server web menyambungnya untuk browser.
// Video ditolak agar tidak menghabiskan kuota transfer hosting; browser membukanya dari Google.
func (s *Service) handleContent(w http.ResponseWriter, r *http.Request) {
	id, ok := command.PathID(w, r, "id")
	if !ok {
		return
	}
	fileID, ok := command.PathID(w, r, "file_id")
	if !ok {
		return
	}
	f, err := readFile(r.Context(), s.pool, id, fileID, "")
	if err == nil && (f.status != "ready" || isVideo(f.media)) {
		err = httpx.NotFound
	}
	if err == nil && s.drive == nil {
		err = storageError(drive.ErrUnavailable)
	}
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	from, to, ok := parseRange(r.Header.Get("Range"), f.size)
	if !ok {
		w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", f.size))
		httpx.WriteError(w, r, httpx.RangeInvalid)
		return
	}
	data, err := s.drive.Read(r.Context(), f.driveID, from, to)
	if err != nil {
		httpx.Fail(w, r, storageError(err))
		return
	}
	kind := "attachment"
	if r.URL.Query().Get("download") != "1" && strings.HasPrefix(f.media, "image/") {
		kind = "inline"
	}
	header := w.Header()
	header.Set("Content-Type", f.media)
	header.Set("Content-Disposition", contentDisposition(kind, f.name))
	header.Set("Cache-Control", "private, no-store")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Accept-Ranges", "bytes")
	header.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", from, from+int64(len(data))-1, f.size))
	header.Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusPartialContent)
	_, _ = w.Write(data)
}

// parseRange menerima bytes=a-b atau bytes=a- dan memotongnya menjadi satu potongan.
func parseRange(header string, size int64) (from, to int64, ok bool) {
	to = size - 1
	if header != "" {
		first, last, dash := strings.Cut(strings.TrimPrefix(header, "bytes="), "-")
		start, err := strconv.ParseUint(first, 10, 62)
		if !strings.HasPrefix(header, "bytes=") || !dash || err != nil || int64(start) >= size {
			return 0, 0, false
		}
		from = int64(start)
		if last != "" {
			end, err := strconv.ParseUint(last, 10, 62)
			if err != nil || int64(end) < from {
				return 0, 0, false
			}
			to = min(to, int64(end))
		}
	}
	return from, min(to, from+drive.MaxRead-1), true
}
