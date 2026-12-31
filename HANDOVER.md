# Project handover — Unggulmart Marketing Workspace

Snapshot 6 Desember 2026 (WITA). Repo `marketing-workspace` berada di `main` pada commit `b74a466` (`feat(api): add shared Chi router and secure HTTP foundation`). Saat snapshot diambil, working tree bersih dan `main` sejajar dengan referensi lokal `origin/main`.

> Pembaruan 31 Desember 2026: M1 sampai M3 sudah dikerjakan, dan aturan `requires_review` di bawah diganti PRD §16.1. Bagian di bawah tetap snapshot sebelum M1-03; ikuti [TODO.md](TODO.md) untuk status terbaru.

**Sampai M1-02 selesai. M1-03 adalah task berikutnya dan belum dimulai.** Progres M1 adalah **2/11 (18,2%)** dan progres implementasi keseluruhan **2/53 (3,8%)**. M1-GATE masih `TODO`. Gunakan [TODO.md](TODO.md) dan Git untuk status terbaru jika repo berubah setelah snapshot ini.

## Konteks produk dan sumber keputusan

Workspace internal untuk satu tim Marketing Unggulmart. Cakupannya task, penyelesaian langsung, review opsional dua arah, event, kalender WITA dengan informasi Hijriyah, reminder, inbox, push, dan PWA. Dashboard merangkum pekerjaan tim. Analytics bisnis, CRM, HR, integrasi kalender eksternal, otomasi WhatsApp, dan offline editing berada di luar cakupan.

Stack target adalah SvelteKit + TypeScript, Tailwind CSS, shadcn-svelte, FullCalendar, Go + Chi, pgx/pgxpool, dan PostgreSQL Neon. Web menangani UI dan konsumsi API melalui `src/lib/api`. Go memiliki business logic, authorization, dan persistence. Deployment menargetkan dua Vercel Projects dengan environment development, preview, dan production terpisah.

Ingat tiga keputusan produk saat mengerjakan task lanjutan:

- `requires_review` default OFF. PIC dapat menyelesaikan task langsung sesuai state machine. Staff dan Supervisor bisa saling mereview sesuai penugasan. Self-approval dilarang dan `Mark as Done` berbeda dari `Approve`.
- Zona aplikasi `Asia/Makassar`. Simpan instant sebagai `timestamptz` dan tanggal tanpa jam sebagai `date`. Gregorian menjadi sumber tanggal dan akhir all-day event bersifat eksklusif.
- Gunakan sesi server dengan cookie HttpOnly/Secure sesuai environment, serta Origin dan CSRF untuk request browser yang mengubah state. Permission berlaku di Go. Akun dinonaktifkan dan histori dipertahankan. Audit dan inbox yang relevan ditulis dalam transaksi mutasi yang sama.

Seluruh dokumen Markdown proyek ada di root. Baca [AGENTS.md](AGENTS.md) dan [WORKFLOW.md](WORKFLOW.md) untuk aturan kerja, [TODO.md](TODO.md) untuk urutan dan acceptance, [PRD.md](PRD.md) untuk requirement, serta [ARCHITECTURE.md](ARCHITECTURE.md) dan [architecture-decisions.md](architecture-decisions.md) untuk batas antarbagian dan ADR. [SKILL.md](SKILL.md) mendefinisikan workflow `implement-task` dan `verify-change` sebagai panduan di repo. Gunakan [README.md](README.md) untuk setup lokal. Jika ada konflik, catat lokasi dan dampaknya sebelum mengubah behavior. Bedakan keputusan tetap, default kerja, dan pertanyaan terbuka di PRD §26.1.

## Baseline implementasi

| Task | Commit | Yang sudah ada |
|---|---|---|
| M1-01 | `a7164b0` | Monorepo pnpm/Go Modules, scaffold web dan API, versi runtime serta dependency dikunci, checks dan smoke test lokal. |
| M1-02 | `b74a466` | Router Chi bersama server lokal/adapter Vercel, config fail-closed, request ID dari server, error JSON, timeout/cancellation, Origin guard dan log dengan daftar field yang diizinkan. |

- [apps/web/src/routes/+page.svelte](apps/web/src/routes/+page.svelte) masih halaman fondasi. Login, shell UI produk, dan dashboard belum dibangun.
- [apps/api/internal/app/config.go](apps/api/internal/app/config.go) memvalidasi `APP_ENV`, `APP_ORIGIN`, timeout, dan flag. Config invalid menghentikan launcher sebelum bind dan menghasilkan JSON 503 pada adapter. Jika ada, `VERCEL_ENV` harus sama dengan `APP_ENV`.
- [apps/api/internal/app/router.go](apps/api/internal/app/router.go) dipakai oleh [launcher lokal](apps/api/cmd/server/main.go) dan [adapter Vercel](apps/api/api/index.go). Middleware dipasang di luar mux karena Chi dapat melewati middleware internal pada mux kosong. Pertahankan penanganan 404/405, request ID, dan redaksi log saat menambah route.
- [apps/api/internal/platform/httpx](apps/api/internal/platform/httpx) menyediakan middleware, error envelope, dan decoder ketat. Batas body 256 KiB. Timeout/cancellation memakai context request yang harus diteruskan ke SQL/IO. Origin guard sudah ada. Session/CSRF dan authorization domain masih menunggu task masing-masing.

Belum ada migration, koneksi database, autentikasi, endpoint produk, OpenAPI/client, dan CI. `openapi.yaml` direncanakan di root pada M1-04. Deployment Vercel nyata, pairing preview, proxy Cookie/Set-Cookie/CSRF, dan runtime limits menunggu pembuktian M1-10. Fixture router dan build lokal sudah tercakup dalam M1-02.

## Tooling dan cara cek lokal

Pin di checkout ini adalah **Node.js 24.24.0**, **pnpm 11.10.0**, **Go 1.27.5**, dan **Chi 5.5.0**. Node/Go diperbarui pada 30 Desember 2026 setelah pemeriksaan rilis keamanan (ADR-003). Perlakukan versi ini sebagai pin repo, serta rujuk ADR-001 untuk alasan dan bukti saat keputusan dibuat. Periksa `.node-version`, `.nvmrc`, `.go-version`, `package.json`, dan `apps/api/go.mod` sebelum bekerja. `.tools/` dan `.cache/` bersifat lokal dan diabaikan Git. Aktifkan toolchain per terminal sesuai README jika folder itu tersedia.

```sh
pnpm check:tooling
pnpm install --frozen-lockfile
pnpm quality
```

Untuk pengujian terfokus, jalankan `pnpm check:api` untuk gofmt/vet, `pnpm test:api` untuk Go tests, dan `pnpm build:api` untuk build API. Jalankan `go test -race ./...` dari `apps/api` dengan toolchain aktif.

Untuk smoke test, jalankan `pnpm dev:web --strictPort` pada satu terminal dan jalankan API dari root di terminal lain:

```sh
APP_ENV=development APP_ORIGIN=http://127.0.0.1:5173 \
  PUSH_ENABLED=false CRON_ENABLED=false pnpm dev:api
```

(Digantikan `pnpm test:e2e` sejak M1-08.) Jalankan `pnpm test:smoke` ketika web di `127.0.0.1:5173` dan API di `127.0.0.1:8080` hidup. Launcher membaca environment proses. [.env.example](.env.example) adalah referensi placeholder. Pada baseline M1-02, GET `/` API diharapkan mengembalikan JSON 404 `NOT_FOUND` dengan `X-Request-ID` yang cocok dengan `error.request_id`. Request POST tanpa Origin yang cocok diharapkan 403.

**Bukti historis M1-02:** `pnpm quality`, `pnpm check:api`, `pnpm build:api`, Go race detector pada empat package, dan smoke lokal tercatat lulus di TODO. Vitest masih mengizinkan nol test file. Verifikasi tersebut mencakup fondasi HTTP, dan pengujian database/auth belum dijalankan. Checks tidak diulang saat membuat dokumen handover ini.

**BUG-001 ditutup pada 30 Desember 2026.** Advisory `deepmerge` ditarik resmi, dan `pnpm audit` bersih setelah pembaruan dependency di ADR-003.

## Lanjutan yang disarankan — M1-03

M1-03 bergantung pada M1-02. Baca PRD §13.1–13.5, §20.1, dan §21.2, serta bagian *Data dan migration boundary* di Architecture sebelum memilih tool, nama file, dan desain schema.

1. Buat SQL migration berversi di `db/migrations/` untuk `users`, `sessions`, `audit_logs`, `workspace_settings`, dan `auth_rate_limits`. Gunakan constraints/index sesuai PRD, FK user dengan `ON DELETE RESTRICT`, dan audit append-only. Uji bahwa runtime role tidak dapat mengubah atau menghapus audit. `audit_logs.event_id` dan FK event baru masuk M4.
2. Siapkan runner terpisah dengan lock agar migration tidak berjalan bersamaan. Gunakan `DATABASE_DIRECT_URL` untuk runner dan `DATABASE_URL` pooled untuk runtime Go, dengan role/kredensial terpisah sesuai arsitektur. Pool kecil dipakai ulang. Jalankan migration melalui runner, di luar startup API, cold start serverless, dan build frontend.
3. Uji apply dari PostgreSQL kosong, perilaku runner saat dijalankan ulang dan saat lock diperebutkan, constraint, dan grant yang relevan. Pakai PostgreSQL disposable atau development terisolasi yang targetnya sudah dipastikan dan diotorisasi. Jika PostgreSQL yang sesuai belum tersedia, selesaikan pekerjaan independen, catat pengujian yang tertunda dan status sesuai bukti. SQLite/mock tidak memenuhi acceptance migration.
4. Jalankan checks Go yang relevan. Isi PIC dan status aktual di TODO, lalu catat command, hasil, keterbatasan, dan perbarui hitungan progres setelah acceptance tercapai. Perbarui README, `.env.example` dengan placeholder, dan ADR bila ada keputusan teknis penting.

M1-04 menangani OpenAPI/client. M1-05 menangani bootstrap/password, dan M1-06 menangani login/session/CSRF. M1-03 menyediakan fondasi schema dan runner. Untuk perpindahan agent ini, pembuatan handover adalah pekerjaan dokumentasi. Pengguna menangani commit sendiri. Push, deploy, akses DB bersama/production, dan perubahan konfigurasi global memerlukan scope dan otorisasi tersendiri.

## Prompt untuk sesi Claude Code saat siap memulai M1-03

```text
Baca HANDOVER.md, AGENTS.md, WORKFLOW.md, PRD.md, ARCHITECTURE.md,
TODO.md, SKILL.md, dan architecture-decisions.md di root repository.
Periksa git status dan bukti M1-01/M1-02, lalu gunakan workflow
implement-task di SKILL.md untuk mengerjakan M1-03 saja.

Gunakan runtime yang dikunci repo. Ikuti staging schema PRD §13.5.
Buat migration runner dengan lock dan pisahkan koneksi direct migration
dari pooled runtime. Uji di PostgreSQL disposable lokal dengan data
sintetis. Jika target pengujian tidak tersedia atau belum dapat dipastikan,
lanjutkan pekerjaan independen dan catat pengujian yang tertunda.

Perbarui TODO dengan status, PIC, command, hasil aktual, dan keterbatasan.
Perbarui README, .env.example, dan ADR yang terdampak.

Berhenti setelah M1-03. Saya yang akan commit. Jangan push, deploy,
akses DB bersama/production, atau ubah konfigurasi global mesin.
```
