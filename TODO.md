# TODO — Unggulmart Marketing Workspace

Diperbarui: 31 Desember 2026 (WITA) · Lokasi: `TODO.md` di root repository.

Pelacak pekerjaan lokal untuk [PRD](PRD.md), [panduan agent](AGENTS.md), dan [architecture](ARCHITECTURE.md). Seluruh dokumen Markdown proyek berada di root; tautan menggunakan lokasi aktual. Tracker mencatat progres; tidak mengubah requirement atau menggantikan acceptance criteria sumber.

## Baseline dan cara pakai

Baseline sebelum M1-01 hanya berisi dokumen proyek di root. Progres implementasi aktual mengikuti tabel dan bukti di bawah; preview/production tidak dianggap selesai dari hasil lokal. Pembuatan/perbaikan dokumen tidak dihitung sebagai progres implementasi.

1. Baca sumber dan pilih task pada milestone pertama yang belum selesai. Jangan mulai milestone berikut sebelum gate sebelumnya `DONE`.
2. Isi PIC pelaksana aktual dan ubah ke `IN_PROGRESS` saat mulai. PIC tracker adalah developer/agent pelaksana, bukan otomatis Sultan/Alvin sebagai PIC task produk. `—` berarti belum ditetapkan.
3. Perbarui baris task yang sama setelah perubahan: status, PIC, serta bukti/catatan. Jangan membuat salinan checklist status di tempat lain.
4. Gunakan `VERIFY` ketika implementasi tersedia tetapi acceptance/checks belum lengkap. Hanya beri `DONE` setelah Definition of Done terpenuhi dan bukti tersedia.
5. Jika terhambat, gunakan `BLOCKED` dan tulis penyebab, ID dependensi, penanggung jawab tindak lanjut serta langkah pembuka blokir. Dependensi yang belum dikerjakan saja tidak otomatis menjadikan semua backlog `BLOCKED`.
6. Perbarui ringkasan milestone, fokus aktif, issue terbuka dan log pada akhir sesi. Simpan perubahan tracker bersama perubahan kode bila repository sudah tersedia.

| Status | Arti |
|---|---|
| TODO | Belum mulai; termasuk menunggu urutan dependensi |
| IN_PROGRESS | Sedang dikerjakan oleh PIC yang terisi |
| VERIFY | Implementasi tersedia, sedang/menunggu verifikasi |
| BLOCKED | Ada hambatan konkret yang dicatat |
| DONE | Acceptance dan checks relevan lulus, bukti tercatat |
| CANCELLED | Dibatalkan dengan alasan dan keputusan scope yang eksplisit; bukan selesai |

Status tracker ini berbeda dari status task produk `todo/in_progress/review/done`. Task `VERIFY` juga tidak berarti review produk.

## Ringkasan progres

Angka `Selesai/Total` hanya menghitung baris implementasi Mx-NN, tidak termasuk gate, issue tambahan, maupun dokumen yang sudah disusun. Persentase = DONE ÷ total task aktif × 100, bukan estimasi waktu/usaha. CANCELLED dikeluarkan dari denominator hanya setelah keputusan scope tercatat; pengurangan scope tidak otomatis meluluskan gate. Ringkasan manual wajib dihitung ulang saat tabel berubah.

| Milestone | Status | Selesai/Total | Progres | Gate |
|---|---|---|---|---|
| M1 — Foundation, database, auth | DONE | 11/11 | 100% | M1-GATE: DONE |
| M2 — Task & Direct Completion | DONE | 8/8 | 100% | M2-GATE: DONE |
| M3 — Review dan file | DONE | 8/8 | 100% | M3-GATE: DONE |
| M4 — Marketing & Dual Calendar | VERIFY | 3/6 | 50% | M4-GATE: VERIFY |
| M5 — Event Reminder | TODO | 0/6 | 0% | M5-GATE: TODO |
| M6 — PWA & Push | TODO | 0/6 | 0% | M6-GATE: TODO |
| M7 — Hardening & Production | TODO | 0/8 | 0% | M7-GATE: TODO |
| **Total implementasi** | **IN_PROGRESS** | **30/53** | **56,6%** | **3/7 gate selesai** |

## Fokus sesi berikutnya

| Task | Aksi berikutnya | PIC | Hambatan aktual |
|---|---|---|---|
| DEC-003 | Pilih referensi Hijriyah Kemenag atau cukup perkiraan | Pemilik | M4-GATE menunggu keputusan ini |

Jangan mengisi tanggal selesai, hasil test, nama branch/commit, atau penerimaan pengguna yang belum terjadi. Tidak ada target tanggal rilis sampai kapasitas pelaksana diketahui.

## Definition of Done per task

Task DONE harus memenuhi kriteria barisnya dan requirement sumber: kontrak/API types serta migration diperbarui bila relevan; aturan bisnis/permission ada di backend; audit/inbox atomik bila dipicu; UI memuat loading/empty/error/conflict sesuai kebutuhan; checks dan test sebanding risiko lulus; docs/env/runbook yang terdampak diperbarui; tidak ada secret atau fitur di luar scope.

Kolom bukti minimal mencatat tanggal WITA, lokasi file/commit/PR bila tersedia, command verifikasi nyata beserta hasil, dan bukti acceptance/manual bila relevan. Jika check tidak dapat dijalankan, catat command, penyebab dan risiko; task tetap VERIFY/BLOCKED bila bukti itu diperlukan untuk selesai. `Kode sudah dibuat` atau `build lulus` saja tidak membuktikan aturan concurrency/security. Tidak perlu test baru untuk perubahan copy kecil tanpa risiko behavior.

Setiap OQ PRD §26.1 dipetakan ke issue keputusan di bawah. Default tetap boleh dipakai untuk pembangunan, tetapi konfirmasi yang diwajibkan harus tercatat pada issue sebelum tenggat task/gate terkait. Jika implementasi tersedia tetapi konfirmasi wajib belum ada, gunakan VERIFY; jangan menutup issue keputusan hanya karena default sudah diimplementasikan. Issue keputusan tidak menambah jumlah 53 task implementasi.

## M1 — Foundation, database, auth

Sumber: PRD §24 dan bagian domain terkait; AGENTS serta architecture berlaku pada semua baris.

| ID | Status | Task | Dependensi | Kriteria selesai | PIC | Bukti / catatan |
|---|---|---|---|---|---|---|
| M1-01 | DONE | Monorepo dan tooling | — | apps/web dan apps/api berjalan lokal; pnpm/Go Modules serta versi kompatibel dikunci. | Codex | 2026-10-29 WITA: apps/web, apps/api/cmd/server, package.json, pnpm-workspace.yaml, pnpm-lock.yaml, go.mod/go.sum, runtime pins dan scripts tersedia. Node 24.22.2/pnpm 11.10.0/Go 1.27.3 terverifikasi; pnpm quality, frozen install, smoke dan Chrome desktop lulus. Unit test bisnis belum ada; detail bukti di bawah, README dan ADR-001. Tidak lanjut M1-02. |
| M1-02 | DONE | Boundary backend dan konfigurasi | M1-01 | Router Chi reusable di server lokal/adapter Vercel; config fail-closed, request ID, errors, timeout dan log teredaksi. | Codex | 2026-10-29 WITA: router Chi bersama server lokal/adapter Vercel, config fail-closed, request ID, JSON error, timeout/cancellation dan log allowlist tersedia. PASS pnpm quality, checks/build backend akhir, Go race dan smoke lokal; detail bukti di bawah serta ADR-002. Tanpa akses database/dependency baru; cloud belum diuji. |
| M1-03 | DONE | Migration runner dan database dasar | M1-02 | Users, sessions, audit, settings, rate limits tersedia; audit belum memiliki event_id sampai M4 sesuai staging PRD §13.5; direct migration terpisah pooled runtime; audit append-only. | Claude Code | 2026-12-30 WITA: db/migrations/00001_foundation.sql, apps/api/cmd/migrate, internal/platform/db, scripts/test-db.mjs. PASS PostgreSQL 17/18 sekali pakai; detail bukti di bawah dan ADR-004. Belum diuji pada Neon; pool belum disambungkan ke router. |
| M1-04 | DONE | OpenAPI baseline dan API client | M1-02 | Auth/users/settings/health terdokumentasi; generated types, envelope/errors/CSRF terpusat dan contract validation tersedia. | Claude Code | 2026-12-30 WITA: openapi.yaml, redocly.yaml, apps/web/src/lib/api. PASS validasi kontrak, drift, 8 test client dan quality; detail bukti di bawah dan ADR-005. Handler belum ada, sehingga kesesuaian respons nyata diuji mulai M1-06. |
| M1-05 | DONE | Bootstrap dan password | M1-03 | CLI bootstrap sekali jalan, Argon2id terukur, temporary password wajib diganti; tidak ada registrasi publik. | Claude Code | 2026-12-30 WITA: apps/api/cmd/bootstrap, internal/auth/password.go, internal/users. PASS pnpm quality, pnpm test:db (bootstrap bersamaan, rollback, audit tanpa rahasia), uji terminal nyata, govulncheck; Argon2id sekitar 17 ms pada Apple M4. Lihat ADR-006. Pembatasan akses sebelum password diganti ditegakkan pada M1-06; Neon dan waktu hash di Vercel belum diuji (M1-10). |
| M1-06 | DONE | Session, login/logout dan CSRF | M1-04, M1-05 | Token hash, secure cookie, expiry/rotation/revoke, Origin dan CSRF multi-tab diuji; rate limit durable. | Claude Code | 2026-12-30 WITA: internal/auth (session, ratelimit, handler), internal/app/routes.go. PASS pnpm quality dan pnpm test:db: hash token, cookie, idle/absolute expiry, rotasi/revoke, Origin, CSRF multi-tab, batas 5 percobaan paralel, batas IP. Lihat ADR-007. IP klien di belakang proxy Vercel dibuktikan pada M1-10. |
| M1-07 | DONE | User management dan workspace settings | M1-06 | Supervisor membuat/mengubah/nonaktifkan akun, reset/role dan jam reminder; last-supervisor guard atomik, session revoke dan audit diuji. Guard tanggung jawab ditambahkan bersama domain: task M2, review M3, event M4. | Claude Code | 2026-12-30 WITA: internal/users (admin, handler), internal/platform/httpx/page.go. PASS pnpm quality dan pnpm test:db: izin Staff/password sementara/anonim, idempotency, version, last-supervisor bersamaan, revoke sesi, audit tanpa rahasia, pagination dan batas hari WITA. Lihat ADR-008. |
| M1-08 | DONE | Shell UI dan auth screens | M1-06 | Login/change-password, sidebar desktop, nav mobile, settings/profile/users; dua sesi terpisah; 401/403 dan return path aman. | Claude Code | 2026-12-30 WITA: apps/web/src/routes, lib/features, lib/server/proxy.ts, e2e/auth.test.ts. PASS pnpm quality dan pnpm test:e2e pada build production: dua sesi beda peran, password sementara, return path aman, konflik versi, keyboard, 360 px dan 1440 px. Lihat ADR-009. Screen reader dan perangkat nyata belum diuji. |
| M1-09 | DONE | CI dan test foundation | M1-01, M1-03, M1-04 | Scripts quality nyata, Svelte/TS/build, gofmt/vet/test, PostgreSQL integration, OpenAPI drift dan secret scan berjalan. | Claude Code | 2026-12-30 WITA: .github/workflows/ci.yml dan .gitleaks.toml ditulis; PASS lokal dan run GitHub pertama pada 491cef5: Quality, Database, Browser, Security. Branch protection belum diatur. |
| M1-10 | DONE | Spike deployment dan pairing environment | M1-06, M1-09 | Dua project Vercel; nested Go routes/query/body, Cookie/Set-Cookie dan CSRF melalui proxy terbukti; preview DB/API terpisah, cron/push OFF. | Claude Code | 2026-12-30 WITA: Neon project (Singapura, PostgreSQL 17) dengan branch preview terpisah sudah dimigrasi; login runtime terbukti bukan anggota neon_superuser, tanpa UPDATE audit dan tanpa DELETE users. Dua project Vercel ter-deploy; production hanya pembuka tanpa env (API 503). PASS pada preview: playwright 6/6 (satu assertion nama cookie HTTPS diperbaiki lalu diulang), nested path/query/body, cookie __Host-/Secure/HttpOnly, CSRF dan Origin langsung maupun lewat proxy, IP pengunjung sama lewat web dan API serta tahan pemalsuan header, 429 setelah 5 gagal, logout. Preview terkunci Vercel Authentication; push OFF dan tidak ada cron. ADR-011–ADR-013. |
| M1-11 | DONE | Catat keputusan runtime dan biaya | M1-10 | ADR adapter/PWA/version/limits/pooling tersedia; paket bisnis dan kebutuhan cron diverifikasi, biaya/budget dicatat tanpa asumsi gratis. | Claude Code | 2026-12-30 WITA: ADR-013 (adapter, versi, limit, pooling, biaya, cron) dari dokumentasi resmi dan pengukuran preview. Pilihan paket untuk pemakaian kantor tetap terbuka pada DEC-002. |
| M1-GATE | DONE | Acceptance milestone | Seluruh task M1 | Dua sesi beda role; Go/Chi Vercel dan cookie/CSRF proxy terbukti; DB preview terpisah; reset/last-supervisor lulus; keputusan biaya tercatat. | Claude Code | 2026-12-30 WITA: dua sesi beda role dan reset/last-supervisor lulus (test:e2e, test:db); Vercel dan cookie/CSRF terbukti pada preview (M1-10); biaya tercatat (ADR-013). Pemilik meminta tanpa biaya; paket sebelum production tetap DEC-002. |

### Bukti M1-01 — 29 Oktober 2026 WITA

Seluruh command memakai toolchain lokal yang diaktifkan sesuai [README](README.md). Source dan pilihan versi dijelaskan pada [ADR-001](architecture-decisions.md). Tidak ada commit, push, deploy, migration, akses DB, atau pekerjaan M1-02.

| Pemeriksaan | Command / metode aktual | Hasil dan batas verifikasi |
|---|---|---|
| Install reproducible | `pnpm install --frozen-lockfile --offline` | PASS; pin exact cocok lockfile, cache tersedia pada mesin ini. Clone baru memakai install frozen tanpa --offline. |
| Quality lokal | `pnpm quality` | PASS; Node/Go pins, svelte-check 0 error/0 warning, gofmt check, go vet ./..., Prettier/ESLint, Vitest, go test ./..., build web adapter Vercel dan binary Go. Vitest/go test belum memiliki unit test bisnis; tidak dihitung sebagai coverage domain. |
| Check setelah perapian akhir | `pnpm check:api`; `pnpm --filter @marketing-workspace/web exec prettier --check package.json` | PASS; gofmt memeriksa seluruh folder API, manifest web akhir sesuai format. |
| Integritas Go Modules | `go mod verify` dari apps/api | PASS; all modules verified. |
| Runtime lama ditolak | `/usr/local/bin/node scripts/check-tooling.mjs` pada Node 24.14.0 | PASS untuk uji negatif; keluar 1 dengan instruksi memakai 24.22.2. Build/check positif memakai Node 24.22.2. |
| Startup lokal | `pnpm dev:web --strictPort`, `pnpm dev:api`, lalu `pnpm test:smoke` | PASS; SSR web 200 berbahasa Indonesia pada 127.0.0.1:5173; server Go/Chi merespons 404 yang diharapkan pada 127.0.0.1:8080 karena belum ada endpoint produk. Memerlukan izin loopback di sandbox sesi ini. |
| Visual | Chrome desktop: buka web lokal dan periksa screenshot | PASS untuk halaman fondasi light mode, judul/copy Indonesia, tanpa data demo. Warning hydration favicon tercatat ketika href menjadi SVG dengan atribut data-codex-favicon-badge yang tidak berasal dari source proyek; bukan klaim runtime tanpa warning. Bukan UAT produk atau uji perangkat mobile. |
| Audit dependency frontend | `pnpm audit --audit-level high`; rincian via `pnpm audit --json` dan `pnpm view deepmerge version --json` | PASS untuk ambang high; 0 high/critical, 1 low pada dependency build, dilacak BUG-001. Patch belum diterbitkan di registry saat pemeriksaan. |
| Svelte autofixer / cloud / domain | Pemeriksaan ketersediaan tool; scope M1-01 | NOT RUN: autofixer tidak tersedia (diganti compiler/typecheck). CI, deployment, DB, auth, PWA/push dan domain belum diimplementasikan/diuji. |

### Bukti M1-02 — 29 Oktober 2026 WITA

PIC: Codex. State awal bersih; bukti M1-01 dan pin Node 24.22.2/pnpm 11.10.0/Go 1.27.3 diperiksa sebelum perubahan. Semua command memakai toolchain lokal dan cache proyek sesuai README.

| Pemeriksaan | Command / metode aktual | Hasil dan batas verifikasi |
|---|---|---|
| Quality repository | `pnpm quality` | PASS: tooling, Svelte/TypeScript 0 error/0 warning, format/lint, gofmt/vet, tests, build web dan Go. Vitest belum memiliki test; Go kini memiliki test pada empat package foundation, bukan coverage bisnis. |
| Backend akhir | `pnpm check:api`; `pnpm build:api`; `go test -race ./...` dari apps/api | PASS setelah perbaikan 405/Allow pada route nested; empat package Go lulus race detector. Percobaan wrapper `pnpm --dir apps/api exec go test -race ./...` gagal karena apps/api bukan package pnpm; command Go langsung dari apps/api lulus. |
| Acceptance HTTP | Test di apps/api/internal/app, internal/platform/httpx, api dan cmd/server | PASS config invalid/fail-closed, env mismatch, push/cron OFF, request ID tidak percaya input, 404/405 JSON termasuk Allow, nested route/query/body dan Cookie/Set-Cookie, Origin negatif, body limit/JSON ketat, panic tanpa bocor partial response, cancellation/timeout/late write, log tanpa data sensitif. Route produk belum dibuat; fixture test memakai data sintetis. |
| Smoke build akhir | `pnpm dev:web --strictPort`; binary `.cache/marketing-api` dengan env development eksplisit; `pnpm test:smoke` | PASS web SSR Indonesia, API JSON404/request ID/no-store dan POST tanpa Origin ditolak403 pada loopback. Server Go mencatat server_started setelah bind. Akses localhost membutuhkan izin sandbox sesi ini. |
| Dependency/pin | `git diff --exit-code -- package.json apps/web/package.json pnpm-lock.yaml pnpm-workspace.yaml apps/api/go.mod apps/api/go.sum .node-version .go-version .nvmrc` | PASS tidak berubah. BUG-001 tetap TODO; audit dependency tidak diulang dan patch tidak diasumsikan tersedia. |
| Dokumentasi/config | .env.example, README, ARCHITECTURE, PRD common HTTP errors dan ADR-002 | Env wajib/default/limits, pola router dan batas verifikasi dicatat; semua Markdown proyek tetap di root. |
| Di luar scope | Cloud, DB, auth, OpenAPI/client generation, CI, browser visual baru | NOT RUN: Vercel routing/proxy/cookie/environment pairing nyata menunggu M1-10; DB M1-03, OpenAPI M1-04 dan auth M1-06 belum dimulai. Tidak ada UI berubah; autofixer tidak tersedia, compiler/typecheck lulus. Tidak commit/push/deploy atau mengubah konfigurasi global mesin. |

### Bukti M1-03 — 30 Desember 2026 WITA

PIC: Claude Code. Database uji selalu container baru dengan data sintetis; tidak ada akses database bersama/production.

| Pemeriksaan | Command / metode aktual | Hasil dan batas verifikasi |
|---|---|---|
| Migration dan runner | `pnpm test:db` (PostgreSQL 17.12, race detector) | PASS: apply dari database kosong, rerun no-op tanpa mengubah data, runner menunggu lock dan tepat satu yang menerapkan, file gagal di-rollback penuh lalu dapat dilanjutkan, status pending/applied. |
| Constraint | Sama | PASS: 15 pelanggaran ditolak dengan SQLSTATE yang diharapkan, termasuk keunikan tanpa beda huruf, token bukan hash, singleton settings, operation key, dan FK RESTRICT. |
| Hak runtime | Sama, melalui OpenPool dan login anggota marketing_app | PASS: UPDATE/DELETE/TRUNCATE audit, hapus user, DDL, dan baca tabel versi ditolak; kegagalan audit membatalkan mutasi dalam transaksi yang sama. |
| Kepekaan test | Salinan terpisah dengan UPDATE audit diberikan dan lock dihapus | PASS untuk uji negatif: kedua kerusakan membuat test terkait gagal. |
| PostgreSQL 18 | Salinan script dengan image postgres:18-alpine | PASS. |
| CLI | `pnpm db:status`, `pnpm db:migrate` dua kali pada container sekali pakai | PASS. |
| Quality dan dependency | `pnpm quality`; `go run golang.org/x/vuln/cmd/govulncheck@latest ./...` | PASS; tidak ada kerentanan Go yang diketahui. `pnpm quality` melewati test integrasi database. |
| Belum diuji | Neon (role, pooler, TLS), restore, CI | NOT RUN: Neon/pairing pada M1-10, CI pada M1-09. |

### Bukti M1-04 — 30 Desember 2026 WITA

PIC: Claude Code.

| Pemeriksaan | Command / metode aktual | Hasil dan batas verifikasi |
|---|---|---|
| Kontrak dan drift | `pnpm check:contract` | PASS: spec valid termasuk contoh; tipe hasil generate sesuai kontrak. |
| Uji negatif kontrak | Salinan kontrak dengan referensi rusak, contoh tidak valid, dan tipe field berubah | PASS: ketiganya ditolak. |
| Client | `pnpm test:web` | PASS 8 test: token CSRF hanya pada mutasi, rotasi, dibuang saat logout/401 sesi dan bertahan saat 403, tidak terbagi antar client; detail error, Retry-After, HTML proxy, jaringan dan pembatalan. |
| Tipe | File sementara dengan header wajib hilang, path salah, dan field password_hash | PASS: svelte-check menolak ketiganya; file dihapus. |
| Quality dan dependency | `pnpm quality`; `pnpm audit` | PASS; audit 0 temuan. |
| Belum diuji | Respons handler nyata terhadap kontrak, proxy, cookie | NOT RUN: handler mulai M1-06, proxy M1-10. |

## M2 — Task & Direct Completion

Sumber: PRD §24 dan bagian domain terkait; AGENTS serta architecture berlaku pada semua baris.

| ID | Status | Task | Dependensi | Kriteria selesai | PIC | Bukti / catatan |
|---|---|---|---|---|---|---|
| M2-01 | DONE | Schema task, child, history dan inbox awal | M1-GATE | Migration task/checklist/comments/links/activity serta inbox dan tabel pendukung sesuai kebutuhan writer; completion CHECK dasar, version/content_revision dan ledger idempotency diuji. Kolom/FK menuju tabel event/round/reminder ditunda sesuai PRD §13.5; inbox task-only. Konfirmasi OQ-02 (DEC-006) sebelum schema final. | Claude Code | 2026-12-30 WITA: db/migrations/00002_tasks.sql. PASS pnpm test:db: rantai kosong, upgrade M1→M2, CHECK completion, hak runtime. DEC-006 selesai. Migration diterapkan pada Neon preview. |
| M2-02 | DONE | Policy, transaction dan idempotency task | M2-01 | Creator/PIC/admin override sesuai matrix; version/revision dan replay key aman; rollback audit/inbox serta SQL parameter diuji. | Claude Code | 2026-12-30 WITA: internal/tasks/policy.go, internal/command. PASS policy_test dan integrasi: matrix izin, override beralasan, replay key, rollback. |
| M2-03 | DONE | Task CRUD, assignment, archive/restore dan guard PIC | M2-02 | Create/read/update/filter/pagination, PIC aktif, review OFF; archive flag; assignment inbox atomik, self-assignment tanpa inbox. Deaktivasi PIC task terbuka ditolak 409 ACTIVE_RESPONSIBILITIES; assignment-versus-deaktivasi diserialisasi melalui lock pengguna dan diuji. | Claude Code | 2026-12-30 WITA: internal/tasks/service.go, query.go; users/admin.go. PASS integrasi: filter, cursor, arsip, inbox atomik, 409 ACTIVE_RESPONSIBILITIES, race assignment-versus-deaktivasi; test gagal bila lock pengguna dilepas. |
| M2-04 | DONE | Checklist, komentar dan file | M2-03 | Limits/reorder tervalidasi; checklist memakai expected_version dan menaikkan task version/content_revision. Komentar memakai Idempotency-Key dan izin, tanpa expected_version maupun kenaikan task version/content_revision; history terisi. Konfirmasi kebijakan komentar OQ-10 (DEC-010) sebelum UAT M2. | Claude Code | 2026-12-30 WITA: Checklist, link, dan komentar tersedia di API dan UI; PASS integrasi dan e2e. 2026-12-31 WITA: Link diganti file (M3) dan komentar dapat diedit/dihapus sesuai DEC-010. PASS integrasi dan e2e. |
| M2-05 | DONE | Start, return dan direct completion | M2-04 | Hanya PIC; todo→in_progress→done; checklist selesai; completed_by/waktu server/method direct dan completion CHECK dasar; transisi ilegal ditolak. Konfirmasi checklist OQ-05 (DEC-009) sebelum UAT M2. | Claude Code | 2026-12-30 WITA: Start, return, complete tersedia di API dan UI; PASS integrasi dan e2e, termasuk checklist belum selesai ditolak. 2026-12-31 WITA: DEC-009 dikonfirmasi pemilik; perilaku tidak berubah. PASS integrasi dan e2e. |
| M2-06 | DONE | Task list/detail dan Kanban | M2-05 | Search/filter, URL detail/drawer, form/conflict states; drag memakai aksi backend, alternatif keyboard; refresh konsisten. | Claude Code | 2026-12-30 WITA: apps/web/src/lib/features/tasks. PASS e2e lokal dan preview: filter URL, halaman detail, konflik versi dengan draft bertahan, drag, tombol keyboard, lebar 360/1440. |
| M2-07 | DONE | Dashboard dan aktivitas awal | M2-03, M2-05 | Mine/team, counts/overdue/recent activities sesuai PRD; pagination; polling ≥60 detik hanya visible/online. | Claude Code | 2026-12-30 WITA: apps/web/src/lib/features/dashboard, lib/shared/poll.ts. PASS poll.test (60 detik, berhenti saat tersembunyi/offline) dan e2e hitungan Beranda. Beranda memuat 20 aktivitas terbaru; pagination tersedia di GET /activities. |
| M2-08 | DONE | Acceptance direct dan race tests | M2-06, M2-07 | Alvin dan Sultan create→start→done; forbidden API, stale version, retry timeout/same key, concurrent mutation, inbox dedup serta race assignment/deaktivasi lulus; OQ-05/OQ-10 terkonfirmasi sebelum UAT. | Claude Code | 2026-12-30 WITA: PASS pnpm quality, test:db, test:e2e 14/14, check:security, audit, CI 1fe47e4 (4 job). Preview: e2e tugas 8/8 dan auth 4/6; dua test auth tidak diulang karena mengandalkan data awal kosong. Memakai akun contoh, bukan Sultan dan Alvin. 2026-12-31 WITA: DEC-009/DEC-010 dikonfirmasi. PASS e2e lokal 20/20 dan e2e tugas pada preview dengan akun contoh. |
| M2-GATE | DONE | Acceptance milestone | Seluruh task M2 | Kedua PIC menjalankan direct completion; completion CHECK, permission/concurrency/idempotency, guard deaktivasi PIC dan assignment inbox tanpa push lulus; OQ-02/OQ-05/OQ-10 memiliki bukti keputusan. | Claude Code | 2026-12-31 WITA: Seluruh task M2 DONE; DEC-006, DEC-009, DEC-010 selesai. UAT dengan akun Sultan dan Alvin tetap di M7. |

## M3 — Review dan file hasil kerja

Sumber: PRD §24 dan bagian domain terkait; AGENTS serta architecture berlaku pada semua baris.

| ID | Status | Task | Dependensi | Kriteria selesai | PIC | Bukti / catatan |
|---|---|---|---|---|---|---|
| M3-01 | DONE | Schema review rounds dan invariant | M2-GATE | Tambah tipe tugas, rounds, file dan notifications.review_id sesuai PRD §13.5; pending round unik, final round immutable. Validasi approved round melengkapi completion CHECK dasar M2; review_sequence/content_revision dan upgrade migration diuji. | Claude Code | 2026-12-31 WITA: db/migrations/00003_review.sql dan 00004_files.sql. PASS test:db: rantai kosong, upgrade, putaran final ditolak trigger. Diterapkan pada Neon preview. |
| M3-02 | DONE | Review wajib/sukarela dan request review | M3-01 | Konten/Flyer milik Staff wajib disetujui Supervisor aktif; selain itu sukarela; PIC/pengaju bukan reviewer, checklist lengkap dan request inbox atomik. | Claude Code | 2026-12-31 WITA: Aturan wajib/sukarela dihitung dari tipe dan role PIC (PRD §16.1). PASS TestRequiresReview, TestStaffContentNeedsSupervisor, TestVoluntaryReview, TestReviewNeedsFile. |
| M3-03 | DONE | Approve dan request changes | M3-02 | Actor/round/version/snapshot tervalidasi; approval method review-approved; perubahan wajib komentar dan inbox; jabatan tidak membatasi review. | Claude Code | 2026-12-31 WITA: PASS TestRevisionRounds, TestDemotedReviewer, TestApproveCancelRace. |
| M3-04 | DONE | Cancel, resubmit, reopen dan reviewer change | M3-03 | Alasan wajib; freeze Review/Done; cancel sebelum edit; resubmit round baru; reopen clear completion kini tanpa menghapus history. | Claude Code | 2026-12-31 WITA: PASS TestCancelAndReopen, TestReviewFreezesContent, TestReassignRecalculatesReview. |
| M3-05 | DONE | Tipe tugas dan administrative override | M3-04 | Ganti tipe tidak dapat menghindari review wajib; no force approve; archive Review ditolak; aksi/allowed_actions konsisten. Konfirmasi kebijakan OQ-04 (DEC-008) sebelum UAT M3. | Claude Code | 2026-12-31 WITA: Sakelar dihapus sesuai DEC-008; ganti tipe Konten/Flyer hanya Supervisor. PASS TestKindCannotDodgeReview. |
| M3-06 | DONE | Perluasan guard deaktivasi untuk review | M3-04 | Guard PIC task terbuka dari M2 tetap lulus; review pending memblok deaktivasi sampai cancel/pemindahan eksplisit. Session/subscription revocation aman; race request-review/deaktivasi diuji. | Claude Code | 2026-12-31 WITA: PASS TestDeactivationGuardAndRace dan TestDeactivationRacesReviewRequest. |
| M3-07 | DONE | Review UI dan history | M3-05 | Tandai Selesai/Minta Review/Setujui/Minta Revisi sesuai konteks; round history, stale notification dan draft conflict ditangani. | Claude Code | 2026-12-31 WITA: Dialog review, riwayat kiriman, papan, dan Perlu dicek. PASS e2e lokal dan preview. |
| M3-08 | DONE | Acceptance review dan concurrency | M3-06, M3-07 | Sultan→Alvin dan Alvin→Sultan; self-approval, direct pada task wajib review, dan stale round ditolak; approve-cancel dan submit bersamaan; completion history lulus. | Claude Code | 2026-12-31 WITA: PASS quality, test:db, test:e2e 20/20, check:security, audit (tanpa high/critical), CI eb93130 (4 job). Preview dengan Google Drive asli: e2e review, file, dan tugas lulus; cron manual menghapus file. Memakai akun contoh. |
| M3-GATE | DONE | Acceptance milestone | Seluruh task M3 | Review dua arah, wajib/sukarela, self-approval, stale round, cancel race, serta history completion lulus; OQ-04 memiliki bukti keputusan sebelum UAT M3. | Claude Code | 2026-12-31 WITA: seluruh task M3 DONE dan DEC-008 selesai; ADR-015, ADR-016. UAT dengan akun Sultan dan Alvin tetap di M7. |

## M4 — Marketing & Dual Calendar

Sumber: PRD §24 dan bagian domain terkait; AGENTS serta architecture berlaku pada semua baris.

| ID | Status | Task | Dependensi | Kriteria selesai | PIC | Bukti / catatan |
|---|---|---|---|---|---|---|
| M4-01 | DONE | Schema event dan event API | M3-GATE | Calendar_events beserta tasks.event_id/audit_logs.event_id/notifications.event_id dan FK/index; CHECK inbox diperluas menjadi tepat satu task/event. All-day/timed union, exclusive end, category/scale/PIC, version/audit, archive/restore; relasi task tanpa cascade archive; upgrade migration diuji. | Claude Code | 2026-12-31 WITA: db/migrations/00005_events.sql, internal/events. PASS test:db: CHECK jadwal, izin, override, replay, versi, arsip, dan upgrade dari M3. ADR-018. |
| M4-02 | DONE | Linked tasks, progress dan guard akun | M4-01 | Linked summary hanya non-archived; tanpa task bukan 0%; event mendatang/berlangsung mencegah deaktivasi PIC sampai dialihkan. | Claude Code | 2026-12-31 WITA: Label event pada tugas, progres, dan guard akun. PASS test:db termasuk balapan deaktivasi melawan pembuatan event. |
| M4-03 | DONE | Calendar read projection dan WITA | M4-02 | Task deadline tidak membuat event record; range ≤93 hari, overlap/filter, date-only/timed/overdue dan ID projection benar. | Claude Code | 2026-12-31 WITA: internal/events/calendar.go. PASS test:db: batas tengah malam WITA, akhir bulan, 93 hari, filter, terlambat, dan ID proyeksi. |
| M4-04 | VERIFY | Provider Hijriyah dan data provenance | M4-03 | Referensi Indonesia diverifikasi dengan URL/hash/cakupan/fixtures; dataset di calendar-data/, provenance di CALENDAR-DATA.md pada root; fallback tabular berlabel; dataset runtime terpaket, bukan HTTP per request. OQ-06 (DEC-003) terjawab sebelum gate M4. | Claude Code | 2026-12-31 WITA: Rumus tabular civil berlabel perkiraan, cocok dengan ICU untuk 36.525 hari; CALENDAR-DATA.md. Referensi Kemenag belum ada; menunggu DEC-003. |
| M4-05 | VERIFY | Event UI dan FullCalendar | M4-03, M4-04 | Month/week, filters, event detail/forms/progress; lifecycle destroy; WITA benar pada timezone perangkat berbeda, metadata Hijriyah terlihat. | Claude Code | 2026-12-31 WITA: Kalender bulan/minggu, form dan halaman event, event terdekat di Beranda. PASS e2e dengan browser America/New_York. Menunggu M4-04. |
| M4-06 | VERIFY | Acceptance kalender | M4-05 | Date-only/all-day/timed, akhir bulan/tahun, arsip, linked task; fallback/dataset QA dan perubahan referensi tidak menggeser Gregorian lulus. | Claude Code | 2026-12-31 WITA: PASS quality, test:db, dan test:e2e lokal. Belum diuji di preview; QA dataset menunggu DEC-003. |
| M4-GATE | VERIFY | Acceptance milestone | Seluruh task M4 | Event dan task projection tanpa duplikat; WITA/date union benar; provenance/fallback Hijriyah serta Gregorian tetap lulus. | Claude Code | 2026-12-31 WITA: Menunggu DEC-003 dan uji preview. |

## M5 — Event Reminder

Sumber: PRD §24 dan bagian domain terkait; AGENTS serta architecture berlaku pada semua baris.

| ID | Status | Task | Dependensi | Kriteria selesai | PIC | Bukti / catatan |
|---|---|---|---|---|---|---|
| M5-01 | TODO | Schema dan generation reminder | M4-GATE | Event_reminders dan notifications.reminder_id beserta FK/index/upgrade migration; H-7/H-3/H-1 atau H-1 default 09.00 WITA; custom/rules=[]; masa lalu skipped; penerima creator+PIC dedup. OQ-03 (DEC-007) dikonfirmasi sebelum UAT M5. | — | — |
| M5-02 | TODO | Revision, reschedule dan cancellation | M5-01 | Jadwal/PIC/rules naikkan revision; cancel pending/delivery lama; scale custom tidak tertimpa; restore regenerasi eksplisit. | — | — |
| M5-03 | TODO | Cron authentication dan bounded dispatch | M5-02 | Bearer secret/flags/no-store; event→reminder locks; maksimum 100 kandidat/budget terverifikasi; catch-up ≤24 jam sebelum event mulai. | — | — |
| M5-04 | TODO | Atomic reminder inbox dan delivery writer | M5-03 | Unique dedupe key, issued+inbox+delivery commit bersama; crash sebelum/sesudah commit pulih; tanpa network I/O di transaksi. | — | — |
| M5-05 | TODO | Reminder UI dan dashboard | M5-04 | Edit rules, skipped/cancelled/scheduled states, upcoming reminder 7 hari; notifikasi snapshot membuka event terkini. | — | — |
| M5-06 | TODO | Scheduler environment dan acceptance | M5-05 | Cron nyata pada environment sesuai dan manual staging terotorisasi; secret, overlap/reschedule/archive/catch-up tests; preview tidak memicu production. OQ-03 terkonfirmasi sebelum UAT; OQ-09 (DEC-002) diputuskan sebelum cron M5 di production. | — | — |
| M5-GATE | TODO | Acceptance milestone | Seluruh task M5 | Cron nyata dan manual staging, secret, dedup, cancellation, catch-up dan race tests lulus; OQ-03 memiliki bukti keputusan sebelum UAT M5. | — | — |

## M6 — PWA & Push

Sumber: PRD §24 dan bagian domain terkait; AGENTS serta architecture berlaku pada semua baris.

| ID | Status | Task | Dependensi | Kriteria selesai | PIC | Bukti / catatan |
|---|---|---|---|---|---|---|
| M6-01 | TODO | Notification center dan preferences | M5-GATE | Inbox/read/unread count/filter/deep link, owner-only/read-all snapshot; preferences hanya mengatur push dan lima trigger PRD lengkap. | — | — |
| M6-02 | TODO | PWA manifest, icons dan satu worker | M6-01 | Manifest/icons/install, satu registrasi SW, cache asset publik saja; update prompt aman, offline notice dan save diblok. | — | — |
| M6-03 | TODO | Opt-in dan subscription lifecycle | M6-02 | Feature detection, denied tidak berulang, VAPID public/config; user+session/device ownership, transfer/logout/revoke; tanpa backlog perangkat baru. | — | — |
| M6-04 | TODO | Push transport dan keamanan endpoint | M6-03 | VAPID private backend; HTTPS/provider allowlist, destination/SSRF/no redirect; payload generik dan same-origin notificationclick. | — | — |
| M6-05 | TODO | Lease, retry dan recovery delivery | M6-04 | SKIP LOCKED, lease token/expiry, network setelah commit; lima percobaan/TTL/jitter/Retry-After; 404/410 disable, revalidasi relevansi/ownership. | — | — |
| M6-06 | TODO | Acceptance PWA/push/perangkat | M6-05 | Fake transport dan perangkat target; inbox bertahan saat gagal; opt-in/denied/logout, crash/retry, SW update/offline/private cache dan deep link diuji; batas perangkat dicatat. OQ-07 (DEC-005) diputuskan sebelum M6 selesai. | — | — |
| M6-GATE | TODO | Acceptance milestone | Seluruh task M6 | PWA/perangkat, opt-in/denied, inbox tahan kegagalan, logout, retry, invalid subscription, deep link dan SW update lulus. | — | — |

## M7 — Hardening & Production

Sumber: PRD §24 dan bagian domain terkait; AGENTS serta architecture berlaku pada semua baris.

| ID | Status | Task | Dependensi | Kriteria selesai | PIC | Bukti / catatan |
|---|---|---|---|---|---|---|
| M7-01 | TODO | Full contract dan requirement audit | M6-GATE | Seluruh endpoint/FR/US/DoD PRD dipetakan ke bukti; generated client tak drift; tidak ada placeholder atau scope liar. | — | — |
| M7-02 | TODO | Security dan cross-feature regressions | M7-01 | IDOR/escalation/CSRF/XSS/SQLi/SSRF/rate limit/revocation diuji; secrets tidak di repo/bundle/log; tidak ada vulnerability kritis terbuka. | — | — |
| M7-03 | TODO | Accessibility dan performance | M7-01 | Keyboard/focus/labels/status bukan warna saja; dataset 10k task/1k event diuji; target p95 warm <1s dan usable ≤3s dinilai, cold start terpisah. | — | — |
| M7-04 | TODO | Release workflow dan environment isolation | M7-02, M7-03 | Migration sekali/lock, backend→web→smoke, job activation; production auto-deploy tidak mendahului schema; secrets dan preview pairing terpisah. | — | — |
| M7-05 | TODO | Backup/restore dan rollback rehearsal | M7-04 | Restore database terpisah serta rollback app kompatibel dibuktikan; target RPO≤24h/RTO≤4h, retensi dan akses operasional disepakati. | — | — |
| M7-06 | TODO | Monitoring, maintenance dan budget | M7-04 | Cron >15m alert, errors/pool/retry/usage; cleanup aman dedup; paket bisnis/cron/backup, budget serta owner operasional dicatat. | — | — |
| M7-07 | TODO | Runbook, README dan UAT | M7-05, M7-06 | Setup/env/deploy/recovery/kalender dan keterbatasan terdokumentasi; Sultan/Alvin menjalankan skenario PRD; hasil penerimaan nyata dicatat. | — | — |
| M7-08 | TODO | Production rollout dan smoke | M7-07 | Gate produksi dan keputusan OQ-01/OQ-08/OQ-09 terpenuhi sebelum produksi/aktivasi cron berbayar sesuai tenggat PRD; deploy sesuai otorisasi, health/auth/read/write/cron/push smoke; versi release dan keputusan lanjut/rollback dicatat. | — | — |
| M7-GATE | TODO | Acceptance milestone | Seluruh task M7 | Semua AC kritis, biaya/sumber kalender, isolation, UAT, restore/rollback, release dan smoke produksi memiliki bukti. | — | — |

## Issue lokal: bug, blocker, dan keputusan

Tidak ada bug implementasi atau blocker yang telah diverifikasi pada baseline. Pertanyaan teknis dan produk di bawah adalah pekerjaan verifikasi/keputusan, bukan laporan kegagalan. Issue tidak menambah scope tanpa keputusan produk. PIC tetap belum ditetapkan; keputusan produk memerlukan konfirmasi pemilik produk sesuai PRD.

| ID | Status | Jenis | Ringkasan / keputusan yang dibutuhkan | Terkait | PIC | Resolusi / bukti |
|---|---|---|---|---|---|---|
| DEC-001 | DONE | Keputusan | Adapter, Go routing, cookie proxy, limits/region dan pasangan preview | M1-10, M1-11 | — | ADR-001 mencatat tooling; ADR-002 mencatat handler Go dan pengujian lokal M1-02. 2026-12-30: dibuktikan pada preview nyata, lihat ADR-011–ADR-013. |
| DEC-002 | TODO | Keputusan | OQ-01: paket bisnis, budget/pemilik akun dan biaya; OQ-09: interval cron dan keterlambatan reminder yang diterima | M1-11, M5-06, M7-06, M7-08 | — | Spike/biaya dicatat M1; OQ-01 sebelum production/cron berbayar; OQ-09 sebelum reminder M5 di production. Verifikasi aktual, tanpa nominal tebakan. 2026-12-30: pemilik produk meminta tanpa biaya. Vercel Terms membatasi Hobby untuk pemakaian pribadi/nonkomersial dan cron Hobby maksimal sekali sehari; pemakaian kantor di Hobby berisiko dan perlu keputusan. Neon Free: 100 CU-hour, 1 GB, restore 6 jam per project. |
| DEC-003 | TODO | Data | OQ-06: sumber/cakupan Hijriyah Indonesia dan fallback yang layak rilis | M4-04, M4-GATE, M7-07 | — | Putuskan pada gate M4; provenance/fixtures serta keterbatasan harus jelas. |
| DEC-004 | TODO | Operasional | OQ-08: retensi, akses recovery, backup storage serta target RPO/RTO | M7-05, M7-06, M7-08 | — | Default PRD dikonfirmasi dan dibuktikan sebelum production. |
| DEC-005 | TODO | Perangkat | OQ-07: matriks perangkat nyata untuk PWA/install/push | M6-06, M6-GATE | — | Putuskan sebelum M6 selesai; catat yang diuji dan yang belum dapat diverifikasi. |
| DEC-006 | DONE | Produk | OQ-02: kecukupan satu PIC/reviewer per task dan satu PIC per event | M2-01, M2-GATE | — | 2026-12-30 WITA: pemilik meminta M2 dikerjakan sampai selesai setelah rencana satu PIC dan satu reviewer per task serta satu PIC per event disampaikan. Sebelumnya: default satu; konfirmasi sebelum schema M2 final, tanpa menganggap revisi dokumen sebagai persetujuan. |
| DEC-007 | TODO | Produk | OQ-03: penerima reminder dan jam default | M5-01, M5-06, M5-GATE | — | Default creator+PIC, 09.00 WITA; konfirmasi sebelum UAT M5. |
| DEC-008 | DONE | Produk | OQ-04: creator boleh mematikan Requires Review dengan alasan/history | M3-05, M3-GATE | — | 2026-12-31 WITA: diputuskan pemilik: review Konten/Flyer milik Staff wajib dan tidak dapat dimatikan siapa pun; tidak ada sakelar. |
| DEC-009 | DONE | Produk | OQ-05: checklist wajib selesai sebelum complete/submit, link tidak wajib | M2-05, M2-08, M2-GATE | — | 2026-12-31 WITA: dikonfirmasi pemilik: semua checklist dicentang sebelum selesai atau minta review. |
| DEC-010 | DONE | Produk | OQ-10: seluruh pengguna aktif boleh komentar, append-only | M2-04, M2-08, M2-GATE | — | 2026-12-31 WITA: diputuskan pemilik: semua pengguna aktif boleh berkomentar; komentar dapat diedit atau dihapus. |
| BUG-001 | DONE | Keamanan dependency | Expected: dependency build tanpa advisory deepmerge; actual: plugin Svelte membawa deepmerge 4.3.1, advisory low GHSA-gcqx-w48m-w2h4 (prototype poisoning). Reproduksi: pnpm audit --json; jalur melalui @sveltejs/vite-plugin-svelte 7.3.1. | M1-09, M7-02 | Codex | Ditutup 2026-12-30: GitHub menarik advisory GHSA-gcqx-w48m-w2h4 pada 2026-11-16 (withdrawn) dan `pnpm audit` tidak lagi melaporkannya. deepmerge 4.3.1 tidak diubah. |

Issue baru memakai ID stabil `BUG-002`, `BLK-001`, atau `DEC-011` berikutnya; jangan daur ulang ID. Tautkan task terdampak. Bug menulis expected/actual, langkah reproduksi, dampak dan bukti. Blocker menulis penyebab/aksi pembuka/owner; keputusan menulis alternatif dan hasil di ADR. Status menggunakan vocabulary tracker yang sama; VERIFY untuk fix/keputusan yang belum dibuktikan. Jangan menyimpan credential, data produksi, atau screenshot sensitif dalam tracker.

Jika task dipecah, pertahankan ID induk dan gunakan suffix `M2-03a`/`M2-03b`, dengan status `induk → anak` dijelaskan. Hitung hanya leaf task pada ringkasan agar tidak double count; gate tetap tidak dihitung. Task baru harus punya milestone, sumber, acceptance dan dependensi. Pembatalan scope harus merujuk keputusan eksplisit, bukan dipakai untuk menghapus kegagalan acceptance.

## Log pembaruan

| Tanggal WITA | ID | Perubahan | Bukti / langkah berikutnya |
|---|---|---|---|
| 2026-10-28 | TRACKER | Baseline TODO.md dibuat dari tiga dokumen; implementasi belum diverifikasi | Mulai M1-01; seluruh task/gate implementasi TODO |
| 2026-10-29 | DOCS | Codex menyelaraskan tujuh dokumen: seluruh Markdown/rujukan di root sesuai permintaan pengguna; guard PIC M2/review M3/event M4, staging migration/FK/completion CHECK, pengecualian version komentar, dan pemetaan seluruh OQ ke DEC-002–DEC-010. | PASS pemeriksaan Python inline: 10 tautan lokal, tabel/fence/whitespace, 53 task/7 gate/dependensi dan 10 OQ terpetakan. PASS validasi YAML/frontmatter SKILL via Ruby/Psych; validator quick_validate.py tidak dapat berjalan karena PyYAML tidak tersedia. Implementasi tetap 0/53, seluruh gate dan keputusan produk tetap TODO; berikutnya M1-01. |
| 2026-10-29 | M1-01 | Codex menyelesaikan monorepo/tooling lokal: TODO → IN_PROGRESS → DONE. Node awal 24.14.0 diganti untuk eksekusi proyek dengan toolchain lokal 24.22.2 setelah verifikasi advisory resmi; Go 1.27.3 disiapkan lokal. | PASS quality/frozen install/smoke/Chrome desktop; unit bisnis belum ada. BUG-001 mencatat satu advisory low build. Progres 1/53 (1,9%); M1 1/11 (9,1%); 0/7 gate. M1-02 belum dimulai; tidak commit/push/deploy. |
| 2026-10-29 | M1-02 | Codex menyelesaikan boundary HTTP lokal: TODO → IN_PROGRESS → DONE; config fail-closed, router bersama, errors/request ID, timeout/cancellation dan log aman. | PASS quality, checks/build backend akhir, race dan smoke; README/env/ADR-002 diperbarui. Progres 2/53 (3,8%); M1 2/11 (18,2%); 0/7 gate. BUG-001 terbuka; M1-03 belum dimulai. Tidak commit/push/deploy/akses DB. |
| 2026-12-30 | BUG-001 / deps | Claude Code memperbarui patch keamanan: Node 24.24.0, Go 1.27.5, SvelteKit 3.1.1, Vite 8.3.8, adapter Vercel 7.0.5, ESLint 10.17.0, typescript-eslint 8.79.0, transitif terkait, dan override tar 8.2.3 (ADR-003). BUG-001 ditutup. | Audit sebelum: 2 critical, 26 high, 18 moderate, 4 low; sesudah: 0. PASS tooling, Svelte/TypeScript, lint, build web/API, Go test + race, smoke lokal. Deployment Vercel belum diuji. Progres tetap 2/53; berikutnya M1-03. |
| 2026-12-30 | M1-03 | Claude Code menyelesaikan migration runner dan database dasar: TODO → IN_PROGRESS → DONE. | PASS test integrasi PostgreSQL 17/18, quality, dan govulncheck; ADR-004. Progres 3/53 (5,7%); M1 3/11 (27,3%); 0/7 gate. Neon belum diuji. Berikutnya M1-04. |
| 2026-12-30 | M1-04 | Claude Code menyelesaikan OpenAPI baseline dan API client: TODO → IN_PROGRESS → DONE. | PASS check:contract, 8 test client, quality dan audit; ADR-005. Progres 4/53 (7,5%); M1 4/11 (36,4%); 0/7 gate. Berikutnya M1-05. |
| 2026-12-30 | M1-05 | Claude Code menyelesaikan bootstrap Supervisor dan password Argon2id: TODO → IN_PROGRESS → DONE. | PASS quality, test:db, uji terminal dan govulncheck; ADR-006. Progres 5/53 (9,4%); M1 5/11 (45,5%); 0/7 gate. Berikutnya M1-06. |
| 2026-12-30 | M1-06 | Claude Code menyelesaikan session, login/logout, ganti password, CSRF dan rate limit: TODO → IN_PROGRESS → DONE. | PASS quality dan test:db; ADR-007. Progres 6/53 (11,3%); M1 6/11 (54,5%); 0/7 gate. Berikutnya M1-07. |
| 2026-12-30 | M1-07 | Claude Code menyelesaikan kelola akun, reset password, pengaturan dan audit administrasi: TODO → IN_PROGRESS → DONE. | PASS quality dan test:db; ADR-008. Progres 7/53 (13,2%); M1 7/11 (63,6%); 0/7 gate. Berikutnya M1-08. |
| 2026-12-30 | M1-08 | Claude Code menyelesaikan login, ganti password, shell desktop/mobile, profil, pengguna dan pengaturan: TODO → IN_PROGRESS → DONE. M1-09 → VERIFY. | PASS quality dan test:e2e; ADR-009. Progres 8/53 (15,1%); M1 8/11 (72,7%); 0/7 gate. |
| 2026-12-30 | M1-09 | CI pertama lulus pada empat job: VERIFY → DONE. DEC-002 mencatat permintaan tanpa biaya dan batas paket gratis. | Progres 9/53 (17,0%); M1 9/11 (81,8%); 0/7 gate. M1-10 menunggu akses dan izin deploy. |
| 2026-12-30 | M1-05–M1-08 | Atas permintaan pemilik produk, panjang password minimal diubah dari 12 menjadi 6 pada PRD, kontrak, backend, dan UI. | ADR-010. PASS quality, test:db, dan test:e2e. Status dan progres tidak berubah. |
| 2026-12-30 | M1-10, M1-11, M1-GATE | Atas izin pemilik, kedua project Vercel di-deploy: pembuka production tanpa env, lalu preview dengan Neon branch preview. Builder Go Vercel menolak impor internal/ dari adapter; diperbaiki dengan paket entry. DEC-001 ditutup. | PASS e2e dan probe keamanan pada preview; ADR-011–ADR-013. Progres 11/53 (20,8%); M1 11/11; 1/7 gate. Perangkat HP nyata dan screen reader belum diuji. Berikutnya M2-01. |
| 2026-12-30 | M2-01–M2-08, M2-GATE | Claude Code menyelesaikan schema, API, dan UI task beserta Beranda, lalu memasangnya di preview. M2-01, M2-02, M2-03, M2-06, M2-07 → DONE; M2-04, M2-05, M2-08 dan gate → VERIFY; DEC-006 → DONE. | PASS quality, test:db, test:e2e, security, audit, CI, dan e2e preview; ADR-014. Progres 16/53 (30,2%); M2 5/8; 1/7 gate. Dataset 10.000 task (M7-03), HP nyata, dan screen reader belum diuji. Berikutnya konfirmasi DEC-009/DEC-010, lalu M3-01. |
| 2026-12-31 | M2, M3 | Claude Code menyelesaikan tipe tugas, review wajib/sukarela, file hasil kerja di Google Drive, edit/hapus komentar, dan pembersihan harian. Pemilik memutuskan DEC-008, DEC-009, DEC-010; M2-GATE dan M3-GATE → DONE. | PASS quality, test:db, test:e2e, security, CI, dan e2e preview; ADR-015, ADR-016. Progres 27/53 (50,9%); 3/7 gate. Belum terbukti: izin Drive lebih dari 7 hari, unduhan lebih dari 300 detik di Vercel, iPhone, dan UAT akun asli. Berikutnya M4-01. |
| 2026-12-31 | M3 | Video diputar langsung dari Google Drive lewat tautan, bukan lewat Vercel (ADR-017), setelah kuota transfer Hobby terlampaui. | PASS quality, test:db, test:e2e lokal; pemutar Google asli dengan CSP aplikasi. Belum diuji di preview dan HP. |
| 2026-12-31 | M4 | Claude Code menyelesaikan event, tugas terkait, kalender bulan/minggu, tanggal Hijriyah perkiraan, dan event terdekat di Beranda. M4-01, M4-02, M4-03 → DONE; M4-04, M4-05, M4-06 dan gate → VERIFY. | PASS quality, test:db, test:e2e lokal; ADR-018. Progres 30/53 (56,6%); 3/7 gate. Belum diuji di preview dan HP nyata; migration 00005 belum diterapkan di Neon. |

Tambahkan satu baris ringkas per perubahan bermakna; status terkini tetap di tabel task. Log tidak menggantikan bukti. Saat bug membuka kembali pekerjaan DONE, ubah task terdampak ke TODO/IN_PROGRESS/BLOCKED sesuai kondisi, tautkan BUG, hitung ulang ringkasan, dan buka kembali gate bila acceptance milestone tidak lagi terpenuhi. Gate yang dibuka kembali menahan milestone lanjutan sampai dampaknya dinilai.
