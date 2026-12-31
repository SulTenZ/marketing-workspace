# Review dan File Hasil Kerja — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Tugas bertipe Konten, Flyer, Dokumen, atau Lainnya dapat menerima file, direview, disetujui, atau diminta revisi di dalam aplikasi.

**Architecture:** Aturan review tetap di `internal/tasks` dan dihitung dari tipe tugas serta role penanggung jawab. File berada di Google Drive: browser mengunggah langsung ke sesi unggah Drive, sedangkan pembacaan lewat API dalam potongan ≤4 MiB yang disambung route SvelteKit. Pengujian memakai Drive tiruan yang berbicara protokol sama, sehingga klien Drive asli ikut teruji.

**Tech Stack:** Go 1.27.5, Chi, pgx, PostgreSQL 17, SvelteKit 3/Svelte 5, Playwright, Google Drive API v3 lewat `net/http` (tanpa SDK).

**Spec:** [REVIEW-FILES-DESIGN.md](REVIEW-FILES-DESIGN.md)

## Global Constraints

- Konten: MP4/MOV, 1 video, maks 1 GB (1.073.741.824 byte). Flyer: PNG/JPG/WebP. Dokumen: XLSX/DOCX/PDF/PNG/JPG/WebP. Flyer dan Dokumen: 10 file, masing-masing 25 MB (26.214.400 byte). Lainnya: tanpa file.
- Konten/Flyer dengan penanggung jawab Staff wajib disetujui Supervisor aktif. Semua jalur lain boleh langsung selesai atau review sukarela.
- Tidak ada self-approval atau force-approve. Selama Review, isi dan file terkunci; komentar tetap boleh.
- Semua checklist dicentang sebelum complete atau request review.
- Video dihapus 7 hari setelah Selesai atau diarsipkan. Pending yang ditinggalkan dihapus setelah 24 jam.
- Tidak ada link publik. Izin Google hanya `drive.file`. Rahasia hanya di environment API; repository ini publik.
- Migration 00001 dan 00002 tidak diedit. Copy berbahasa Indonesia, waktu WITA. Semua Markdown di root.
- Setiap perubahan endpoint: ubah `openapi.yaml`, jalankan `pnpm --filter @marketing-workspace/web api:generate`, lalu `pnpm check:contract`.
- Jangan menyentuh container rooma/sakala atau production.

## Review Focus

1. Penanggung jawab diganti Staff↔Supervisor saat tugas berjalan: kewajiban review ikut berubah saat itu juga (Task 2).
2. Reviewer diturunkan menjadi Staff setelah diminta: approve untuk review wajib ditolak, cancel tetap bisa (Task 2).
3. File kosong atau file lain yang diberi nama `.mp4`: ditolak setelah unggah dan tidak muncul di tugas (Task 6).
4. Nama file berisi emoji, kutip, atau baris baru: tampil dan terunduh dengan aman (Task 6).
5. Tab ditutup di tengah unggahan: tidak menghalangi unggahan baru dan tidak dihitung sebagai file (Task 6).

## Peta file

| File | Tanggung jawab |
|---|---|
| `db/migrations/00003_review.sql` | Tipe tugas, putaran review, edit/hapus komentar, jenis notifikasi |
| `db/migrations/00004_files.sql` | `task_files`; menghapus `task_links` |
| `apps/api/internal/tasks/review.go` | Request, approve, minta revisi, cancel, reopen |
| `apps/api/internal/tasks/comments.go` | Tambah, ubah, hapus komentar (dipindah dari service.go) |
| `apps/api/internal/tasks/files.go` | Aturan file, mulai/selesai unggah, hapus, baca, purge |
| `apps/api/internal/drive/` | Klien Drive; `drivetest/` berisi server tiruan |
| `apps/api/cmd/drive-auth`, `cmd/fakedrive` | Izin OAuth sekali jalan; Drive tiruan untuk e2e |
| `apps/web/src/lib/features/tasks/review-panel.svelte`, `files.svelte`, `upload.ts` | UI review, UI file, pengirim potongan |
| `apps/web/src/routes/files/[task]/[file]/+server.ts` | Menyambung potongan API menjadi satu respons |

---

### Task 1: Edit dan hapus komentar

**Files:** Create `db/migrations/00003_review.sql` (bagian komentar), `internal/tasks/comments.go`. Modify `handler.go`, `query.go`, `model.go`, `openapi.yaml`, `comments.svelte`, `activity.ts`. Test `internal/app/tasks_integration_test.go`, `e2e/tasks.test.ts`.

**Interfaces — Produces:**
- `PATCH /tasks/{id}/comments/{comment_id}` body `{body}` → Comment; `DELETE` alamat sama → 204. Keduanya memakai `Idempotency-Key`, tanpa versi tugas.
- Comment JSON tambahan: `edited_at: string|null`, `can_edit: bool`, `can_delete: bool`.
- `(s *Service) UpdateComment(ctx, cmd, id, commentID, body string) (Comment, error)`, `DeleteComment(ctx, cmd, id, commentID string) error`.

- [ ] **Step 1: Tulis test gagal** `TestCommentEditAndDelete`: penulis mengubah → 200 dan `edited_at` terisi; Supervisor mengubah komentar Staff → 403; Staff menghapus komentar Supervisor → 403; Supervisor menghapus komentar Staff → 204 dan komentar hilang dari GET; mengulang DELETE dengan key sama → 204; komentar terhapus diubah → 404; tugas diarsipkan → 409 `TASK_ARCHIVED`; versi tugas tidak berubah; riwayat memuat `comment.update` dan `comment.delete` dengan `before_data`/`after_data` NULL.
- [ ] **Step 2:** `pnpm test:db -run TestCommentEditAndDelete` → FAIL (405).
- [ ] **Step 3: Migration.** Kolom `edited_at`, `deleted_at`, `deleted_by`; CHECK body menjadi boleh kosong hanya bila `deleted_at` terisi; hapus mengosongkan body. GRANT UPDATE hanya pada `(body, edited_at, deleted_at, deleted_by)`.
- [ ] **Step 4: Implementasi** kedua fungsi lewat `run`/`onTask` yang ada, agar replay dan riwayat seragam.
- [ ] **Step 5: UI.** Tombol Ubah dan Hapus menurut `can_edit`/`can_delete`, label "diedit", konfirmasi sebelum hapus. Hapus hint "Komentar tidak dapat diubah atau dihapus." E2E: ubah lalu hapus komentar sendiri.
- [ ] **Step 6:** Jalankan `pnpm test:db`, `pnpm quality`, `pnpm test:e2e` → lulus. Commit `feat(tasks): edit and delete comments`.

### Task 2: Tipe tugas dan review di backend

**Files:** Modify `00003_review.sql`, `model.go`, `policy.go`, `service.go`, `query.go`, `handler.go`, `httpx/errors.go`, `notifications/inbox.go`, `users/admin.go`, `openapi.yaml`. Create `internal/tasks/review.go`. Test `policy_test.go`, `internal/app/review_integration_test.go`, `cmd/migrate/integration_test.go`.

**Interfaces — Produces:**
- `kind`: `content|flyer|document|other`, default `other`; ada di Create, Update, Summary, dan filter `GET /tasks?kind=`.
- `func requiresReview(kind, assigneeRole string) bool`. JSON `requires_review` tetap ada sebagai nilai turunan.
- Action baru: `request_review`, `approve`, `request_changes`, `cancel_review`, `reopen`.
- `POST /tasks/{id}/request-review` `{expected_version, reviewer_id}`; `/tasks/{id}/reviews/{review_id}/approve` `{expected_version}`; `/request-changes` `{expected_version, note}`; `/cancel` `{expected_version, reason}`; `/tasks/{id}/reopen` `{expected_version, reason}`. Semua mengembalikan Task.
- Task JSON `reviews: [{id, round, status, requested_by, reviewer, note, requested_at, decided_at}]`, terbaru dulu. `status`: `pending|approved|changes_requested|cancelled`.
- `GET /tasks?reviewing=true`: tugas Review dengan reviewer = pengguna. `GET /dashboard` counts mendapat `review`.
- Error: 409 `REVIEW_REQUIRED` "Konten dan flyer dari Staff harus disetujui Supervisor."; 403 `SELF_APPROVAL_FORBIDDEN`; 422 pada `reviewer_id`.
- `notifications.Review(ctx, tx, event, actorID, recipientID, taskID, reviewID string) error`; event `review_requested|changes_requested|task_approved`; dedupe `event:review_id:recipient`.

- [ ] **Step 1: Tulis `TestRequiresReview`** — tabel 4 tipe × 2 role; true hanya untuk `content`/`flyer` dengan `staff`.
- [ ] **Step 2: Tulis test integrasi gagal:**
  - `TestStaffContentNeedsSupervisor`: complete → 409 `REVIEW_REQUIRED`; reviewer Staff lain → 422; reviewer Supervisor → `review`; approve → `done`, method `review-approved`, `completed_by` = Supervisor.
  - `TestVoluntaryReview`: konten Supervisor dan dokumen Staff dapat complete langsung; Staff dapat approve konten Supervisor.
  - `TestRevisionRounds`: note kosong → 422; revisi → `in_progress`, putaran 2 baru; approve memakai id putaran 1 → 409; kedua putaran tetap terbaca.
  - `TestReviewFreezesContent`: PATCH, checklist, dan archive saat Review → 409; komentar → 201.
  - `TestCancelAndReopen`: alasan wajib; reopen mengosongkan completion; konten Staff wajib review lagi.
  - `TestKindCannotDodgeReview`: Staff mengganti `content`→`other` → 403; Supervisor → 200.
  - `TestReassignRecalculatesReview`: konten Staff dipindah ke Supervisor → complete 200; arah sebaliknya → 409.
  - `TestDemotedReviewer`: reviewer diturunkan → approve 403, cancel oleh pembuat 200; deaktivasi reviewer dengan review pending → 409 `ACTIVE_RESPONSIBILITIES`.
  - `TestApproveCancelRace`: 10 pasang bersamaan → tepat satu berhasil tiap pasang, satu notifikasi keputusan.
- [ ] **Step 3:** Jalankan keduanya → FAIL.
- [ ] **Step 4: Migration.** Tambah `tasks.kind`; hapus `requires_review` beserta constraint-nya; tabel `task_reviews` dengan `UNIQUE(task_id, round)`, partial unique `WHERE status='pending'`, `content_revision`, `note`, dan trigger yang menolak perubahan putaran final; tambah `notifications.review_id` dan tiga type. Test migrasi: upgrade dari data 00002 menghasilkan `kind='other'`; runtime tidak dapat mengubah putaran final.
- [ ] **Step 5: Implementasi `review.go`.** Kunci task dahulu, lalu putaran. Approve memeriksa ulang role reviewer bila wajib, `content_revision`, dan versi. Bila penanggung jawab baru sama dengan `reviewer_id`, kosongkan `reviewer_id`.
- [ ] **Step 6:** `pnpm test:db`, `pnpm quality` → lulus. Commit `feat(tasks): add task kinds and review rounds`.

### Task 3: UI tipe tugas dan review

**Files:** Create `review-panel.svelte`, `request-review-dialog.svelte`. Modify `tasks.svelte.ts`, `task-dialog.svelte`, `task-detail.svelte`, `task-badges.svelte`, `task-board.svelte`, `tasks-panel.svelte`, `dashboard.svelte`, `activity.ts`. Test `e2e/review.test.ts`.

**Interfaces — Consumes:** endpoint, Action, dan `reviews` dari Task 2. **Produces:** `kindLabel = {content:'Konten', flyer:'Flyer', document:'Dokumen', other:'Lainnya'}`.

- [ ] **Step 1: Tulis e2e gagal:**
  - Staff membuat Konten → tombol Tandai Selesai tidak ada → Minta Review (reviewer terisi otomatis bila hanya satu Supervisor) → Supervisor melihatnya pada **Perlu dicek** di Beranda → Minta Revisi "Logonya kekecilan" → Staff melihat catatan → kirim ulang → badge "Kiriman ke-2" → Setujui → Selesai.
  - Supervisor membuat Konten → Tandai Selesai dan Minta Review tersedia.
  - Papan memiliki kolom Menunggu Review; drag Dikerjakan→Menunggu Review membuka pemilih reviewer.
  - Lebar 360 dan 1440 tidak melebar.
- [ ] **Step 2:** `pnpm test:e2e` → FAIL pada review.test.
- [ ] **Step 3: Implementasi.** Tombol hanya dari `allowed_actions`. Drag Review→Selesai memanggil approve; Review→Dikerjakan memanggil minta revisi untuk reviewer atau cancel untuk yang lain.
- [ ] **Step 4:** `pnpm quality` dan `pnpm test:e2e` → lulus. Commit `feat(web): add task kinds and review flow`.

### Task 4: Izin Google dan uji coba Drive

Berhenti di sini sampai pemilik menyelesaikan izin Google. Task 1–3 tidak bergantung pada task ini.

**Files:** Create `apps/api/cmd/drive-auth/main.go`. Kode uji coba hanya di scratchpad dan tidak di-commit.

**Interfaces — Produces:** file env (mode 0600, di luar repository) berisi `DRIVE_CLIENT_ID`, `DRIVE_CLIENT_SECRET`, `DRIVE_REFRESH_TOKEN`, `DRIVE_FOLDER_ID`.

- [ ] **Step 1:** `drive-auth -out <file>` menjalankan OAuth loopback dengan PKCE dan `state`, scope `drive.file`, `access_type=offline`, membuat folder, lalu menulis file. Token tidak pernah dicetak. Menolak menulis di dalam repository.
- [ ] **Step 2: Pandu pemilik:** buat project Google Cloud, aktifkan Drive API, layar izin External berstatus **In production**, client OAuth tipe Desktop; jalankan `drive-auth` di terminalnya. Client preview dan production terpisah.
- [ ] **Step 3: Uji di preview** dengan video 500 MB: unggah langsung dari browser (header Origin saat membuat sesi), putuskan koneksi di tengah, lanjutkan; putar dan geser di Chrome dan Safari iPhone lewat potongan 4 MiB yang disambung server web.
- [ ] **Step 4: Catat** waktu mulai putar, koneksi, transfer Vercel, dan perilaku `files.generateIds` serta `about.get` dengan scope `drive.file` pada ADR-015. Lulus bila putar mulai ≤5 detik dan unggahan melanjutkan. **Bila gagal: berhenti, laporkan ke pemilik, ganti Task 5 ke R2.** Hapus file dan deployment uji coba.
- [ ] **Step 5:** Commit `feat(files): add Drive authorization command`.

### Task 5: Klien Drive dan Drive tiruan

**Files:** Create `internal/drive/drive.go`, `internal/drive/drivetest/server.go`, `internal/drive/drive_test.go`, `cmd/fakedrive/main.go`. Modify `app/config.go`, `app/config_test.go`, `.env.example`.

**Interfaces — Produces:**
```go
func New(cfg Config, client *http.Client) *Client // Config: ClientID, ClientSecret, RefreshToken, FolderID, BaseURL
func (c *Client) StartUpload(ctx context.Context, name, mediaType string, size int64, origin string) (fileID, uploadURL string, err error)
func (c *Client) Size(ctx context.Context, fileID string) (int64, error)
func (c *Client) Read(ctx context.Context, fileID string, from, to int64) ([]byte, error) // to inklusif, maks 4 MiB
func (c *Client) Delete(ctx context.Context, fileID string) error // 404 dianggap berhasil
func (c *Client) FreeBytes(ctx context.Context) (int64, error)
var ErrNotFound, ErrUnavailable error
```
`BaseURL` lain dari Google hanya diterima pada `APP_ENV=development` (`DRIVE_BASE_URL`). Keempat variabel DRIVE_* harus lengkap atau kosong semua.

- [ ] **Step 1: Test gagal terhadap `drivetest`:** token disimpan sampai 60 detik sebelum kedaluwarsa dan dibuat sekali untuk 20 panggilan bersamaan; 401 memicu satu pembaruan; unggahan dilanjutkan setelah 308; `Read` mengembalikan tepat rentang yang diminta; 5xx dan timeout → `ErrUnavailable`; error tidak memuat token atau URL sesi. Config: tiga dari empat variabel → ditolak; base URL khusus di preview → ditolak.
- [ ] **Step 2:** `go test ./internal/drive/... ./internal/app/` → FAIL.
- [ ] **Step 3: Implementasi** dengan `net/http`; ID file dibuat dulu lewat `files.generateIds` supaya server tidak mempercayai ID dari browser.
- [ ] **Step 4:** Test lulus dengan `-race`. Commit `feat(files): add Google Drive client`.

### Task 6: File tugas di backend

**Files:** Create `db/migrations/00004_files.sql`, `internal/tasks/files.go`, `internal/tasks/files_test.go`, `internal/app/files_integration_test.go`. Modify `handler.go`, `model.go`, `query.go`, `service.go`, `review.go`, `app/routes.go`, `httpx/errors.go`, `openapi.yaml`. Hapus seluruh jalur link beserta testnya.

**Interfaces — Consumes:** `drive.Client`. **Produces:**
- `POST /tasks/{id}/files` `{name, size}` → `{file_id, upload_url, media_type}`; tipe media ditentukan server dari ekstensi.
- `POST /tasks/{id}/files/{file_id}/finish` `{}` → Task.
- `DELETE /tasks/{id}/files/{file_id}` dengan `If-Match` → Task.
- `GET /tasks/{id}/files/{file_id}/content` dengan `Range` → 206, maksimal 4 MiB; `?download=1` memaksa attachment.
- Task JSON `files: [{id, name, media_type, size, uploaded_by, created_at, removed_at}]`. Hanya file siap; video yang sudah dibersihkan tetap muncul dengan `removed_at`.
- `(s *Service) PurgeFiles(ctx context.Context, limit int) (int, error)`.
- Error: 422 pada `name`/`size`/`file`; 409 `FILE_REQUIRED`, `STORAGE_FULL`; 503 `FILE_STORAGE_UNAVAILABLE`.

- [ ] **Step 1: Test unit gagal:** `TestFileRules` (setiap ekstensi, huruf besar, batas tepat dan batas+1, `.xls/.doc/.xlsm/.svg/.html/.exe` ditolak, Lainnya menolak semua); `TestSniff` (tanda awal MP4/MOV, PNG, JPG, WebP, PDF, ZIP untuk Office; file kosong dan file salah nama ditolak); `TestContentDisposition` (emoji, kutip, CR/LF, nama 255 karakter).
- [ ] **Step 2: Test integrasi gagal** memakai `drivetest`:
  - `TestUploadLifecycle`: mulai → kirim → finish → muncul; versi dan content_revision naik; finish diulang → hasil sama.
  - `TestAbandonedUpload`: pending tidak tampil, tidak menghalangi unggahan baru, tidak memenuhi `FILE_REQUIRED`.
  - `TestVideoReplacement`: video lama baru ditandai hapus saat video baru selesai.
  - `TestFilePermissions`: bukan pemilik → 403; saat Review/Selesai/Arsip → 409; tanpa sesi GET content → 401; file milik tugas lain → 404.
  - `TestReviewNeedsFile`: Konten, Flyer, Dokumen tanpa file → 409 `FILE_REQUIRED`; Lainnya → 200; complete langsung tanpa file → 200.
  - `TestDriveDown`: endpoint file 503, sedangkan GET dan PATCH tugas 200.
  - `TestFinishRaceWithReview`: finish bersamaan dengan request review → file tidak pernah bertambah setelah status Review.
  - `TestTenFileLimit`: dua finish bersamaan pada file ke-10 → satu berhasil.
- [ ] **Step 3:** Jalankan → FAIL.
- [ ] **Step 4: Migration.** `task_files` (id, task_id, uploaded_by, name, media_type, size, drive_id UNIQUE, status `pending|ready`, created_at, ready_at, removed_at, purged_at); hapus `task_links`; GRANT SELECT, INSERT, UPDATE tanpa DELETE.
- [ ] **Step 5: Implementasi.** Panggilan Drive selalu di luar transaksi. Finish memeriksa ukuran dan 4 KiB pertama, lalu mengunci task dan memeriksa ulang status serta jumlah. Kind tidak dapat diganti selama ada file siap. Sebelum mulai, tolak bila `FreeBytes` < ukuran + 1 GB. Respons content memakai `Cache-Control: private, no-store` dan `nosniff`; inline hanya untuk gambar dan video.
- [ ] **Step 6:** `pnpm test:db`, `pnpm quality` → lulus. Commit `feat(files): attach work files to tasks`.

### Task 7: UI file

**Files:** Create `upload.ts`, `upload.test.ts`, `files.svelte`, `routes/files/[task]/[file]/+server.ts`, `lib/server/ranges.ts`, `lib/server/ranges.test.ts`. Modify `task-detail.svelte`, `proxy.ts`, `vite.config.ts`, `scripts/local-stack.mjs`. Hapus `links.svelte`. Test `e2e/files.test.ts`.

**Interfaces — Produces:**
```ts
export async function uploadFile(file: File, url: string, onprogress: (ratio: number) => void, signal: AbortSignal, send?: typeof fetch): Promise<void>; // potongan 8 MiB
export function stitch(load: (from: number, to: number) => Promise<Response>, range: string | null): Promise<Response>;
```

- [ ] **Step 1: Test unit gagal.** `uploadFile`: lanjut dari header `Range` pada 308; setelah error jaringan menanyakan posisi lalu melanjutkan, maksimal 5 kali dengan jeda naik; batal menghentikan; file 0 byte ditolak. `stitch`: tanpa Range → 200 isi lengkap; `bytes=0-` dan `bytes=100-` → 206 dengan `Content-Range` benar; Range tidak sah → 416; browser memutus → berhenti mengambil potongan.
- [ ] **Step 2: E2E gagal:** Staff mengunggah MP4 kecil pada Konten, progress tampil, video dapat diputar (`readyState ≥ 2`) oleh Supervisor; Flyer menampilkan gambar; XLSX hanya punya Unduh dan nama file unduhan benar; membuka `/files/...` tanpa login → 401; file `.txt` ditolak dengan pesan; lebar 360 aman.
- [ ] **Step 3: Implementasi.** CSP `connect-src` = self dan `UPLOAD_ORIGIN` saat build, default `https://www.googleapis.com`. `local-stack` menjalankan `cmd/fakedrive`. Proxy meneruskan `range`, `content-range`, `accept-ranges`, `content-length`, `content-disposition`. Peringatan sebelum menutup halaman saat unggahan berjalan. Video yang sudah dihapus menampilkan "Video dihapus otomatis 7 hari setelah selesai." Bila video gagal diputar, tampilkan ajakan mengunduh.
- [ ] **Step 4:** `pnpm quality`, `pnpm test:e2e` → lulus. Commit `feat(web): upload and preview work files`.

### Task 8: Pembersihan otomatis, preview, dan dokumen

**Files:** Modify `files.go`, `app/routes.go`, `app/config.go`, `apps/api/vercel.json`, `.env.example`, `PRD.md`, `AGENTS.md`, `ARCHITECTURE.md`, `TODO.md`, `README.md`, `architecture-decisions.md`. Test `files_integration_test.go`.

**Interfaces — Produces:** `GET /api/v1/internal/cron/files` dengan `Authorization: Bearer CRON_SECRET`; jadwal harian `0 19 * * *` (03.00 WITA).

- [ ] **Step 1: Test gagal `TestPurge`:** tugas Selesai 6 hari → video tetap; 7 hari → video dihapus, gambar tetap; arsip 7 hari → video dihapus; dibuka kembali sebelum jadwal → tetap; pending >24 jam dan file yang dihapus pengguna → dihapus; Drive gagal → dicoba lagi berikutnya; dua proses bersamaan → aman; tanpa atau salah secret → 401; satu panggilan maksimal 100 file.
- [ ] **Step 2:** Jalankan → FAIL.
- [ ] **Step 3: Implementasi.** Tandai `removed_at` di transaksi yang mengunci task, commit, hapus di Drive, lalu isi `purged_at`.
- [ ] **Step 4: Dokumen.** Ubah aturan PRD dan AGENTS sesuai bagian "Perubahan pada aturan lama" di spec; perbarui baris M3 di TODO dan hitung ulang progres; tutup DEC-008, DEC-009, DEC-010; tulis ADR-016.
- [ ] **Step 5: Cek penuh.** `pnpm quality`, `pnpm test:db`, `pnpm test:e2e`, `pnpm check:security`, `pnpm audit`; push; CI hijau.
- [ ] **Step 6: Preview.** Migrasi Neon branch preview, isi env Drive preview, deploy kedua project, jalankan e2e ke preview, panggil cron secara manual (cron Vercel hanya berjalan di production), minta pemilik mencoba video di iPhone.
- [ ] **Step 7:** Commit `feat(files): purge finished videos and document the flow`.
