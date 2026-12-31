# marketing-workspace

Workspace internal Marketing Unggulmart untuk task, file hasil kerja, review, event, kalender WITA, reminder, notifikasi, dan PWA. Stack yang direncanakan: SvelteKit/TypeScript, Go/Chi, dan PostgreSQL Neon.

Status per 31 Desember 2026: M1 selesai serta M2 (task) dan M3 (review dan file) terpasang pada preview Vercel/Neon; belum ada production yang dapat dipakai. Web memuat Beranda, daftar/papan/detail tugas, login, ganti password, profil, kelola pengguna, dan pengaturan; lokal dan adapter Vercel Go memakai router HTTP bersama, konfigurasi eksplisit, request ID, error JSON, timeout dan log aman. API task, login, sesi, kelola akun, pengaturan, dan audit administrasi tersedia di atas PostgreSQL. Status task/gate serta bukti terbaru dikelola hanya di [TODO.md](TODO.md).

Seluruh dokumen Markdown proyek berada di root repository:

| Dokumen | Peran |
|---|---|
| [PRD.md](PRD.md) | Kebutuhan produk, aturan bisnis, milestone, dan pertanyaan terbuka |
| [ARCHITECTURE.md](ARCHITECTURE.md) | Ownership, struktur kode, dan aliran data |
| [AGENTS.md](AGENTS.md) | Aturan agent dan invariant teknis |
| [TODO.md](TODO.md) | Task, dependensi, keputusan terbuka, progres, dan bukti |
| [SKILL.md](SKILL.md) | Panduan workflow berulang untuk proyek ini |
| [WORKFLOW.md](WORKFLOW.md) | Otonomi, izin, verifikasi, dan serah terima |

Keputusan tooling dan boundary HTTP dicatat di [architecture-decisions.md](architecture-decisions.md). Sumber tanggal Hijriyah dicatat di [CALENDAR-DATA.md](CALENDAR-DATA.md). Dokumen deployment.md dan runbook.md akan dibuat di root saat dibutuhkan milestone. Kontrak API berada di [openapi.yaml](openapi.yaml), saat ini mencakup endpoint M1 sampai M4; status handler ada di TODO.

Kode berada di apps/web dan apps/api. SQL migration berada di db/migrations/, dan asset dataset Hijriyah direncanakan di calendar-data/. Default produk tetap mengikuti PRD sampai dikonfirmasi sesuai tenggatnya.

## Tooling yang dikunci

| Tool / library | Versi |
|---|---|
| Node.js LTS | 24.24.0 |
| pnpm | 11.10.0 |
| Go | 1.27.5 |
| SvelteKit / Svelte | 3.1.1 / 5.57.3 |
| TypeScript / Vite | 6.0.3 / 8.3.8 |
| Tailwind CSS / shadcn-svelte | 4.3.3 / 1.7.1 |
| Chi | 5.5.0 |
| pgx / goose | 5.14.1 / 3.30.2 |

Node 24.24.0 memuat perbaikan [rilis keamanan resmi Desember 2026](https://nodejs.org/en/blog/vulnerability/december-2026-security-releases) untuk lini 24. Pin ini berlaku saat verifikasi 30 Desember 2026, bukan jaminan bebas kerentanan baru; tinjau advisory kembali sebelum preview/production. Runtime di luar pin ditolak oleh pemeriksaan tooling.

Pin runtime ada di .nvmrc, .node-version, .go-version dan engines package.json. Dependency frontend memakai versi exact dan pnpm-lock.yaml; Go memakai go.mod/go.sum. Gunakan pnpm, bukan lockfile dari package manager lain.

## Mencoba aplikasi dengan cepat

Dengan Docker menyala dan toolchain aktif (lihat bagian berikut):

```sh
pnpm install --frozen-lockfile
pnpm dev:stack
```

Perintah ini membuat PostgreSQL sekali pakai, menjalankan API dan web, lalu mencetak alamat beserta akun contoh. Ctrl-C menghentikan semuanya dan **menghapus seluruh data**.

## Menjalankan lokal

Pasang Node 24.24.0 melalui version manager pilihan (misalnya `nvm install` lalu `nvm use` dari root), pnpm 11.10.0, serta Go 1.27.5 dari [distribusi resmi Go](https://go.dev/dl/). Pada mesin sesi implementasi, Node dan Go juga sudah diekstrak ke .tools/ dari archive resmi dengan checksum SHA-256 terverifikasi. Folder ini diabaikan Git dan tidak ikut clone.

Untuk menggunakan toolchain lokal yang tersedia pada mesin ini, jalankan dari root pada setiap terminal:

```sh
export PATH="$PWD/.tools/node/bin:$PWD/.tools/go/bin:$PATH"
export GOCACHE="$PWD/.cache/go-build"
export GOMODCACHE="$PWD/.cache/go-mod"
```

Export PATH tersebut tidak mengganti Node global mesin. Bila memakai runtime yang sudah dipasang lewat version manager, cukup pastikan `node --version` dan `go version` cocok dengan tabel. Cache Go di .cache/ bersifat lokal dan tidak ikut Git.

Install dependency dan periksa versi:

```sh
pnpm install --frozen-lockfile
(cd apps/api && go mod download)
pnpm check:tooling
```

Terminal pertama menjalankan web:

```sh
API_ORIGIN=http://127.0.0.1:8080 pnpm dev:web --strictPort
```

Buka http://127.0.0.1:5173/. Pada terminal kedua, aktifkan toolchain yang sama, lalu isi konfigurasi development secara eksplisit sebelum menjalankan API:

```sh
export APP_ENV=development
export APP_ORIGIN=http://127.0.0.1:5173
export DATABASE_URL='postgres://APP_LOGIN:PASSWORD@127.0.0.1:5432/DB?sslmode=disable'
export CSRF_SECRET="$(openssl rand -hex 32)"
export RATE_LIMIT_SECRET="$(openssl rand -hex 32)"
export IDEMPOTENCY_SECRET="$(openssl rand -hex 32)"
export PUSH_ENABLED=false
export CRON_ENABLED=false
pnpm dev:api
```

API mendengarkan pada 127.0.0.1:8080. GET `/` atau path domain yang belum tersedia menghasilkan 404 JSON dengan `error.code=NOT_FOUND` dan `error.request_id` yang sama dengan header X-Request-ID. POST/PATCH/PUT/DELETE tanpa Origin yang cocok ditolak 403, termasuk ke route yang belum tersedia. Endpoint yang tersedia: `/healthz`, `/readyz`, `/api/v1/auth/*`, `/api/v1/users`, dan `/api/v1/admin/*`; endpoint lain mengikuti TODO. Hentikan server dengan Ctrl-C/SIGTERM; launcher membatalkan context request dan memberi shutdown budget 5 detik. Pada sandbox yang membatasi port/socket, perintah dev dan test browser memerlukan izin loopback.

## Konfigurasi HTTP M1-02

[.env.example](.env.example) hanya referensi placeholder. Launcher tidak membaca .env secara otomatis; isi environment proses melalui export seperti contoh lokal atau konfigurasi deployment. Tidak ada fallback ke production/development jika nilai wajib hilang atau salah. Jangan menyimpan nilai secret pada file yang ikut Git.

| Variabel | Aturan |
|---|---|
| APP_ENV | Wajib: development, preview, atau production |
| APP_ORIGIN | Wajib: satu origin canonical, tanpa path, trailing slash, query, fragment, userinfo, wildcard, atau default port eksplisit. Development memakai localhost/IP loopback; preview/production memakai HTTPS non-loopback. |
| VERCEL_ENV | Opsional untuk host portable/lokal; bila disediakan provider harus sama dengan APP_ENV. Nilai kosong ditolak. |
| HTTP_ADDR | Opsional; default 127.0.0.1:8080, wajib IP loopback dan port 0–65535. Port 0 untuk port lokal otomatis. Hanya launcher lokal yang menggunakannya; adapter tidak membuat listener. |
| DATABASE_URL | Wajib: koneksi pooled dengan login runtime. Non-lokal wajib TLS. |
| CSRF_SECRET / RATE_LIMIT_SECRET / IDEMPOTENCY_SECRET | Wajib: minimal 32 karakter dan saling berbeda. Mengganti CSRF_SECRET membuat semua sesi harus masuk ulang. |
| PROXY_SECRET | Opsional, bernilai sama di web dan API, minimal 32 karakter. Tanpa nilai, batas login per IP dipakai bersama oleh semua pengunjung web. |
| API_BYPASS_SECRET | Opsional, hanya server web pada preview: Protection Bypass Vercel milik project API. |
| MONITORING_TOKEN | Opsional: bearer untuk `/readyz`, minimal 32 karakter. Tanpa nilai, `/readyz` selalu 401. |
| CRON_SECRET | Opsional: bearer untuk pembersihan file harian, minimal 32 karakter. Tanpa nilai, `/api/v1/internal/cron/files` selalu 401 dan file yang dihapus tidak pernah hilang dari Drive. |
| DRIVE_CLIENT_ID / DRIVE_CLIENT_SECRET / DRIVE_REFRESH_TOKEN / DRIVE_FOLDER_ID | Opsional, diisi keempatnya atau tidak sama sekali. Tanpa nilai, unggah dan lihat file menjawab 503. Buat dengan `pnpm drive:auth`. |
| DRIVE_BASE_URL | Hanya development dan loopback: alamat Drive tiruan. |
| UPLOAD_ORIGIN | Hanya build web: origin unggah pada CSP; default `https://www.googleapis.com`. |
| API_ORIGIN | Hanya server web, wajib: origin backend tanpa path; HTTPS kecuali loopback. Tanpa nilai, `/api/v1` menjawab 503. |
| REQUEST_TIMEOUT | Opsional; default 10s, rentang 1s–30s |
| LOG_LEVEL | Opsional; default info; debug/info/warn/error |
| PUSH_ENABLED / CRON_ENABLED | Reminder dan push belum diimplementasikan (pembersihan file tidak memakai flag ini): tidak diisi atau false. true, kosong, dan nilai lain ditolak pada M1-02, termasuk production. |

String kosong pada konfigurasi opsional yang diisi juga ditolak. Konfigurasi invalid membuat launcher berhenti dengan exit 1 sebelum membuka listener; adapter serverless mengembalikan 503 SERVICE_UNAVAILABLE dengan request ID dan tanpa membocorkan nilainya. Adapter menginisialisasi handler sekali per instance; perubahan environment memerlukan instance/cold start baru.

Batas IO berasal dari konfigurasi server. Launcher memakai read-header timeout 5s, read/write timeout REQUEST_TIMEOUT+5s, idle timeout 60s, dan batas header 16 KiB. Batas request JSON 256 KiB; decoder menolak UTF-8 invalid, unknown fields, dan lebih dari satu nilai JSON. Handler domain berikutnya tetap wajib memvalidasi field bisnis dan menggunakan decoder bersama. Respons 405 menyertakan Allow untuk metode route yang sah, termasuk nested route.

Timeout/cancellation menghasilkan JSON 503 REQUEST_TIMEOUT/REQUEST_CANCELLED. Response handler dibuffer oleh net/http.TimeoutHandler; partial success/panic atau late write tidak boleh mengganti error yang committed. Handler tetap wajib meneruskan context ke IO/SQL dan berhenti ketika dibatalkan. Goroutine request standar ini tidak dipakai sebagai worker sesudah response, tidak menyediakan streaming/Hijacker/Flusher, dan bukan scheduler/background job.

Log JSON hanya memuat metadata yang diizinkan: waktu/level/message, request ID, action, method standar, status, error_code generik HTTP_XXX, latency, serta kode startup/panic tetap. Error 5xx juga membawa `cause` berupa kode teknis seperti SQLSTATE, bukan pesan error. Tidak mencatat URL/path/query, IP/forwarded headers, body, Cookie/Set-Cookie, Authorization/CSRF, arbitrary error atau panic value. Request ID dibuat server; header request ID dari klien diabaikan. Boundary tidak mempercayai forwarded headers dan tidak membuka CORS. Origin guard ini belum menggantikan session/CSRF/authorization yang dikerjakan di milestone auth.

Pemeriksaan APP_ENV/VERCEL_ENV dan bentuk origin tidak membuktikan pasangan web/API benar secara operasional. Go/Chi routing, pairing, dan Cookie/Set-Cookie melalui proxy sudah dibuktikan pada preview ([ADR-013](architecture-decisions.md)); ulangi pemeriksaan itu untuk production.

## Database dan migration

Migration SQL bernomor berada di `db/migrations/` dan tidak boleh diubah setelah diterapkan; koreksi memakai file baru. Runner dijalankan operator atau release workflow, tidak pernah oleh API, cold start, atau build web.

```sh
export DATABASE_DIRECT_URL='postgres://OWNER:PASSWORD@DIRECT_HOST/DB?sslmode=verify-full'
pnpm db:status
pnpm db:migrate
```

Periksa baris `Target:` yang dicetak runner sebelum melanjutkan pekerjaan lain. Runner memakai advisory lock (menunggu maksimal 60 detik) dan menerapkan tiap file dalam satu transaksi, sehingga file yang gagal dapat diperbaiki lalu dijalankan ulang. Endpoint pooler Neon dan koneksi non-lokal tanpa TLS ditolak. Tidak ada perintah down; gunakan forward-fix.

Migration membuat role grup `marketing_app` tanpa login. Buat login runtime sekali per environment dengan role pemilik, lalu pakai login itu pada `DATABASE_URL`:

```sql
CREATE ROLE app_login LOGIN PASSWORD '...' IN ROLE marketing_app;
```

Di Neon, buat login ini melalui SQL, bukan Console/CLI/API Neon. Role yang dibuat lewat Console menjadi anggota `neon_superuser` yang dapat menulis semua tabel, sehingga audit tidak lagi append-only. Login preview dibuat dengan cara ini dan haknya sudah diperiksa.

### Membuat Supervisor pertama

Setelah migration dan login runtime tersedia, jalankan sekali per environment dari terminal interaktif:

```sh
export DATABASE_URL='postgres://APP_LOGIN:PASSWORD@POOLED_HOST/DB?sslmode=verify-full'
pnpm db:bootstrap -username NAMA -name 'Nama Tampilan' -email EMAIL
```

`-email` opsional. Periksa baris `Target:` sebelum mengetik password; ketikan tidak ditampilkan, dan password tidak diterima dari argumen, environment, atau pipe. Password ini sementara dan wajib diganti saat login pertama. Perintah ditolak bila sudah ada akun, termasuk akun nonaktif, sehingga bukan jalur recovery. Akun berikutnya dibuat Supervisor melalui aplikasi (M1-07).

`pnpm test:db` membutuhkan Docker. Script membuat PostgreSQL 17 sekali pakai pada port loopback acak, menjalankan test integrasi, lalu menghapus container. Tanpa `TEST_DATABASE_URL`, test integrasi dilewati oleh `pnpm test`; jadi `pnpm quality` saja tidak membuktikan perubahan schema.

## Kontrak API dan client

[openapi.yaml](openapi.yaml) adalah sumber tipe API. Setelah mengubahnya, jalankan `pnpm api:generate` dan commit hasilnya bersama kontrak; `src/lib/api/generated/` tidak diedit manual. `pnpm check:contract`, bagian dari `pnpm check`, memvalidasi kontrak beserta contohnya dan gagal bila tipe hasil generate sudah basi.

Frontend memanggil API hanya melalui `createApiClient` di `apps/web/src/lib/api/client.ts`. Client mengirim token CSRF pada mutasi, menyimpannya di memori, dan melempar semua kegagalan sebagai `ApiError`. Buat client di browser atau per request; jangan membuat satu instance modul yang dipakai bersama saat SSR.

## Pemeriksaan lokal

| Command dari root | Fungsi |
|---|---|
| `pnpm check:tooling` | Menolak runtime Node/Go yang berbeda dari pin |
| `pnpm format` / `pnpm format:api` | Merapikan source web / Go |
| `pnpm lint` | Prettier check dan ESLint web |
| `pnpm api:generate` / `pnpm check:contract` | Membuat tipe TypeScript dari openapi.yaml / memvalidasi kontrak dan drift |
| `pnpm check` | Tooling, kontrak, Svelte/TypeScript, gofmt check, go vet |
| `pnpm test` | Vitest dan go test |
| `pnpm build` | Build web dengan adapter Vercel dan binary Go lokal di .cache/ |
| `pnpm quality` | Seluruh checks, lint, test dan build di atas |
| `pnpm test:db` | Seluruh test Go termasuk integrasi migration, constraint, lock, hak role dan bootstrap pada PostgreSQL sekali pakai (Docker) |
| `pnpm db:status` / `pnpm db:migrate` | Melihat / menerapkan migration ke `DATABASE_DIRECT_URL` |
| `pnpm db:bootstrap` | Membuat Supervisor pertama pada `DATABASE_URL` |
| `pnpm dev:stack` | Aplikasi lengkap dengan database dan akun contoh sekali pakai (Docker) |
| `pnpm test:e2e` | Playwright terhadap build production di port 15173/18080 (Docker, Chrome) |
| `pnpm check:security` | govulncheck dan pemindaian rahasia pada seluruh riwayat Git |
| `pnpm audit --audit-level high` | Memeriksa advisory dependency frontend pada registry |

Go kini memiliki test config, boundary HTTP, adapter, dan launcher: empty-router 404, error/Origin, header/cookie forwarding fixture, redaksi, panic/partial response, timeout/cancellation/late write, body limit/UTF-8/unknown fields serta request ID konkuren. Jalankan `go test -race ./...` dari apps/api untuk race detector. Test tersebut tidak memakai database; test database dijalankan terpisah lewat `pnpm test:db`.

Vitest menguji client API, proxy, dan return path; Playwright menguji alur login dan administrasi. CI (`.github/workflows/ci.yml`) menjalankan quality, test database, test browser, dan pemeriksaan keamanan pada setiap push ke main dan pull request. Svelte autofixer tidak tersedia; svelte-check dipakai sebagai alternatif.

Visual halaman fondasi diperiksa pada Chrome desktop. Sesi browser otomatis mencatat warning hydration pada favicon yang berubah menjadi SVG dengan atribut `data-codex-favicon-badge`; markup tersebut tidak berasal dari source proyek. Pemeriksaan ini bukan klaim runtime browser tanpa warning atau uji mobile; verifikasi kembali tanpa modifikasi favicon dari tooling saat menguji UI/auth berikutnya.

`pnpm audit` pada 30 Desember 2026 tidak menemukan advisory setelah pembaruan dependency di [ADR-003](architecture-decisions.md). BUG-001 ditutup karena advisory `deepmerge` ditarik resmi. `pnpm-workspace.yaml` memuat satu override: `tar` 8 untuk `@mapbox/node-pre-gyp`; hapus setelah paket itu memakai `tar` >=8. Ulangi audit sebelum preview/production.

Build lokal dan preview yang lulus bukan bukti kesiapan production; gate itu tetap terbuka di TODO. Migration baru diuji pada PostgreSQL lokal sekali pakai, belum pada Neon.
