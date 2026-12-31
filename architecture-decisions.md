# Architecture decisions — Unggulmart Marketing Workspace

## ADR-001 — Tooling lokal M1-01

Tanggal: 29 Oktober 2026 WITA. Status: dipakai dan diverifikasi untuk fondasi lokal; keputusan platform/cloud pada DEC-001 belum selesai.

Gunakan pnpm workspace untuk apps/web dan Go Modules mandiri untuk apps/api. Tidak menambah monorepo orchestrator. Frontend dibuat melalui sv 1.1.1 dengan template minimal TypeScript, Svelte 5 runes, Tailwind, ESLint, Prettier, Vitest, dan adapter Vercel. Fondasi shadcn-svelte 1.7.1 menggunakan preset Vega/neutral dan font Inter lokal dari package, tanpa mengaktifkan dark mode atau modul produk.

Versi terverifikasi: Node 24.22.2, pnpm 11.10.0, Go 1.27.3, SvelteKit 3.1.0, Svelte 5.57.3, TypeScript 6.0.3, Vite 8.3.5, Tailwind 4.3.3, Chi 5.5.0. Daftar dependency exact ada pada package.json web dan go.mod; dependency transitif dikunci melalui pnpm-lock.yaml dan go.sum.

Node global mesin awalnya 24.14.0. [Advisory resmi Oktober 2026](https://nodejs.org/en/blog/vulnerability/october-2026-security-releases) menyediakan patch lini 24 pada 24.22.1. Gunakan 24.22.2, yang tercantum pada [daftar rilis resmi](https://nodejs.org/en/blog/release), dan tolak 24.14.0 melalui engines serta check-tooling. Tidak menganggap satu patch menjamin bebas celah selamanya. Pemilihan ini tidak mengidentifikasi secara pasti berita viral yang dimaksud pengguna; yang dipenuhi adalah memakai lini LTS dengan patch setelah advisory terbaru yang diverifikasi.

Karena Go belum tersedia dan Node global lebih lama, pengujian memakai archive resmi Node/Go yang diekstrak lokal ke .tools/, tanpa mengubah instalasi global. SHA-256 diverifikasi terhadap [SHASUMS resmi Node](https://nodejs.org/dist/v24.22.2/SHASUMS256.txt) dan [metadata rilis Go](https://go.dev/dl/?mode=json):

| Archive yang digunakan | SHA-256 |
|---|---|
| node-v24.22.2-darwin-arm64.tar.gz | aa9549349e47dffaa42dcf95d6e06ade8c4bdafc980979883b88767670df385a |
| go1.27.3.darwin-arm64.tar.gz | dd3908cf20959d798c1e06ebe5b72213f0505ce01373b40ce3110975a6cd99c2 |

Toolchain/cache/build lokal diabaikan Git. Pengguna lain memasang versi yang sama melalui version manager/distribusi resmi; .tools/ tidak menjadi prasyarat tersembunyi di repository. Cara aktivasi dan command tersedia pada README.md.

Scaffold SvelteKit 3 menempatkan konfigurasi `sveltekit(...)` dan adapter dalam vite.config.ts, serta memakai package imports `#lib`/`#lib/*`. Ikuti hasil CLI ini daripada menambahkan svelte.config.js dari contoh versi lama; alias components.json disesuaikan ke #lib. Ownership lib/api, features, dan Go tetap mengikuti ARCHITECTURE.md. Belum ada SvelteKit server route, server action, SQL, atau backend produk kedua.

API M1-01 hanya listener Go/Chi loopback tanpa endpoint bisnis. Belum ada internal/app, adapter Vercel Go, config environment, auth, database, atau kontrak endpoint. Itu sengaja dibatasi ke M1-01; M1-02 membentuk wiring router reusable dan middleware. Adapter Vercel frontend sudah menghasilkan build lokal, tetapi routing Go, pairing environment, cookies, runtime limits dan deployment belum diverifikasi.

Audit dependency frontend saat setup melaporkan advisory low [GHSA-gcqx-w48m-w2h4](https://github.com/advisories/GHSA-gcqx-w48m-w2h4) pada deepmerge 4.3.1 transitif dari @sveltejs/vite-plugin-svelte 7.3.1. Pembaruan transitif diperiksa, tetapi registry masih menerbitkan 4.3.1 sebagai latest. Klarifikasi atribusi: ≥4.3.2 berasal dari metadata audit; advisory GitHub yang diperiksa mencantumkan belum ada patched version. Angka itu bukan bukti patch resmi tersedia. Tidak memakai override ke versi yang tidak tersedia, tidak mengubah source dependency, dan tidak menonaktifkan audit. BUG-001 tetap terbuka; tidak ada temuan high/critical pada audit M1-01. Keamanan domain, cloud, dan production belum dinilai melalui pemeriksaan ini.

## ADR-002 — Boundary HTTP dan konfigurasi M1-02

Tanggal: 29 Oktober 2026 WITA. Status: default implementasi yang dipakai dan diuji lokal; verifikasi platform/cloud tetap pada M1-10. Tidak mengubah permission, state machine atau keputusan produk terbuka.

internal/app memiliki Config/LoadConfig, constructor NewRouter, logger, dan factory cold start FromEnvironment. cmd/server dan api/index.go menggunakan constructor/factory tersebut. Tidak membuka pool, membaca DATABASE_URL/secrets, memasang route domain, atau menambahkan dependency pada task ini.

APP_ENV dan APP_ORIGIN wajib, tanpa fallback. Environment hanya development/preview/production; VERCEL_ENV opsional namun harus cocok jika ada. Development memakai origin loopback, preview/production HTTPS non-loopback. Bentuk origin canonical diperiksa tanpa request DNS/HTTP. Tidak menganggap validasi bentuk/marker sebagai bukti pasangan environment aktual; pairing web/API/database diuji kemudian.

Default launcher loopback 127.0.0.1:8080; HTTP_ADDR menolak bind ke audience publik. Request timeout default 10s (konfigurasi 1–30s), read-header timeout 5s, read/write timeout request+5s, idle 60s, max header 16 KiB. Port lokal 0 diperbolehkan untuk pengujian ephemeral. Default ini belum dibuktikan terhadap batas Vercel; adapter tidak memakai listener atau server IO timeout lokal. Seluruh variabel dan batas dicatat di README/.env.example; file .env tidak dibaca otomatis.

Config invalid menghentikan launcher sebelum listen. Adapter memakai sync.OnceValue tanpa listener/loop/IO database; kegagalan konfigurasi menjadi handler JSON 503 dan log startup berkode tetap, bukan panic/config dump. State cold start invalid dipertahankan sampai instance baru. Cron/push belum tersedia sehingga flag selain false ditolak, termasuk pada production, sampai milestone terkait mengimplementasikan lifecycle-nya.

Urutan boundary aktual: request ID server → security/no-store headers → safe access log → recovery → deadline → exact Origin guard untuk unsafe method → body limit → Chi mux. Boundary berada DI LUAR mux: test awal membuktikan fast path empty mux Chi melewati Mux.Use pada 404. Router kecil membungkus *chi.Mux agar startup dapat memasang route dan ServeHTTP selalu melewati chain yang sama. Tidak menambah dummy/public endpoint untuk mengatasi fast path tersebut.

Request ID memakai crypto/rand, diabaikan bila berasal dari header klien. Error envelope mengikuti PRD §14 dengan fields object dan pesan Bahasa Indonesia dari katalog tetap, tanpa arbitrary error text. Status 405/413/415 dan 503 timeout/cancellation diperjelas pada PRD sebagai perilaku HTTP umum. Tidak membuat kontrak endpoint/client generator sebelum baseline M1-04; endpoint domain belum tersedia.

Gunakan net/http.TimeoutHandler untuk buffering dan pembatalan context. Recovery ditempatkan di luarnya agar panic setelah partial write tidak mengirim success/Set-Cookie parsial. Guard completion menolak success sesudah context dibatalkan, termasuk race completion-versus-cancellation; late write ditolak. Cancellation parent yang menghasilkan 503 kosong dinormalisasi menjadi envelope JSON. Handler domain tetap wajib menghormati context dan tidak mengandalkan goroutine setelah response; streaming/Flusher/Hijacker bukan kebutuhan rilis ini.

Request JSON dibatasi 256 KiB dan UTF-8 valid; unknown fields, extra JSON value dan Content-Type salah ditolak tanpa detail decoder. Fixture route hanya berada pada test. Origin guard awal tidak menggantikan auth/session/CSRF dan tidak mempercayai forwarded headers atau membuka CORS. Semua endpoint privat tetap harus memasang auth saat domain tersedia.

Redaksi log dilakukan dengan allowlist metadata, bukan regex yang mencoba menebak secret. URL/path/query, IP, headers, body, error text dan panic value tidak masuk log. Kode HTTP generik, request ID, status dan latency tersedia; panic/config event memakai kode tetap. Raw transport diagnostics net/http lokal dibuang agar tidak membawa input/stack trace; lifecycle dan boundary tetap dicatat terstruktur. Tidak mengubah global slog/logger atau environment mesin.

Test memakai env/header/body sintetis dan httptest, termasuk handler Vercel serta server lokal tanpa deployment. Header Cookie/Set-Cookie fixture yang bertahan di router bukan bukti proxy cookie end-to-end. Go race detector, checks repository dan smoke TCP lokal melengkapi bukti M1-02; M1-03, CI, cloud routing, proxy cookie, session, DB dan cron tetap di luar scope. BUG-001 tetap terbuka dan dependency/pin tidak diubah.

## ADR-003 — Pembaruan patch keamanan toolchain dan dependency

Tanggal: 30 Desember 2026 WITA. Status: dipakai dan diuji lokal; menggantikan versi pin pada ADR-001, bukan keputusan lainnya.

Audit ulang menemukan 50 advisory (2 critical, 26 high, 18 moderate, 4 low), semuanya pada dependency development/build. Versi baru: Node 24.24.0, Go 1.27.5, SvelteKit 3.1.1, Vite 8.3.8, @sveltejs/adapter-vercel 7.0.5, ESLint 10.17.0, dan typescript-eslint 8.79.0. Dependency transitif cross-spawn, semver, postcss-selector-parser, dan @vercel/nft ikut naik dalam rentang yang diizinkan. SvelteKit dan Vite sengaja tetap di lini minor yang sama. Hasil `pnpm audit` setelahnya: tidak ada advisory.

Satu override dipakai: `@mapbox/node-pre-gyp>tar` ke 8.2.3. node-pre-gyp 2.0.3 meminta tar ^7, sedangkan sebagian besar perbaikan hanya ada di tar 8. node-pre-gyp masuk melalui adapter Vercel → @vercel/nft dan memakai tar untuk memasang/mengemas binary native. Modulnya terbukti dapat dimuat dan build web lulus, tetapi ekstraksi binary native lewat tar 8 tidak diuji. Hapus override setelah node-pre-gyp memakai tar >=8.

Archive resmi di .tools/ diverifikasi terhadap [SHASUMS Node](https://nodejs.org/dist/v24.24.0/SHASUMS256.txt) dan [metadata rilis Go](https://go.dev/dl/?mode=json):

| Archive yang digunakan | SHA-256 |
|---|---|
| node-v24.24.0-darwin-arm64.tar.gz | a729e07b7a04780eaf657544ab0a6d6c25a64a06f835cbc4caf50d9fe4126e14 |
| go1.27.5.darwin-arm64.tar.gz | fc3e42ad253316ca380b8c79650e5949a2070035240bcba14020400eef19d2b0 |

Dukungan Node/Go versi ini di Vercel belum dibuktikan dan tetap menjadi bagian M1-10.

## ADR-004 — Migration runner, role database, dan pool M1-03

Tanggal: 30 Desember 2026 WITA. Status: dipakai dan diuji pada PostgreSQL 17 dan 18 lokal; perilaku Neon dibuktikan pada M1-10.

**Goose 3.30.2 sebagai library, bukan golang-migrate.** PRD §13.5 meminta satu tool dan menyebut golang-migrate sebagai contoh. Goose mencatat versi dalam transaksi yang sama dengan perubahan schema, sehingga file gagal tidak meninggalkan status dirty yang perlu dipaksa manual. `cmd/migrate` hanya menyediakan `up` dan `status`; tidak ada down karena rollback memakai forward-fix. File dibaca dari `db/migrations/` karena go:embed tidak dapat menjangkau folder di luar module Go.

**Lock.** Session advisory lock PostgreSQL dengan batas tunggu 60 detik. Lock ini tidak aman melalui transaction pooler, sehingga host `-pooler.` ditolak. Pengenalan pooler hanya berdasarkan pola nama Neon; pooler lain harus dihindari operator.

**Role.** Migration membuat `marketing_app` NOLOGIN dan memberi hak minimum: audit_logs hanya SELECT/INSERT; users tanpa DELETE; workspace_settings hanya SELECT/UPDATE. Login dan password dibuat operator di luar repository. Append-only berlaku untuk role runtime, bukan pemilik schema. Setiap migration berikutnya wajib memberi GRANT eksplisit untuk tabel barunya.

**Pool.** `platform/db.OpenPool` memakai MaxConns 3, MinConns 0, dan mode query tanpa named prepared statement agar aman pada transaction pooling. Koneksi non-lokal tanpa TLS ditolak, termasuk default `sslmode=prefer`. `require` diterima tetapi tidak memverifikasi sertifikat; gunakan `verify-full`. Pool belum disambungkan ke router karena belum ada endpoint yang memerlukan database.

**Detail schema yang tidak dirinci PRD.** Email wajib memuat `@`, pasangan dari larangan `@` pada username. token_hash wajib 32 byte (SHA-256). audit_logs.request_id wajib terisi, sehingga CLI/job membuat ID sendiri. must_change_password default true.

## ADR-005 — Kontrak OpenAPI dan client M1-04

Tanggal: 30 Desember 2026 WITA. Status: dipakai dan diuji lokal; belum ada handler yang memenuhi kontrak ini.

**Cakupan.** openapi.yaml memuat endpoint M1: auth, users, admin users/settings/audit, dan health. Endpoint domain lain dari PRD §14.2 ditambahkan pada milestone masing-masing agar kontrak tidak menebak detail yang belum dikerjakan.

**Tool.** openapi-typescript 7.13.0 membuat tipe, openapi-fetch 0.17.0 menjadi client bertipe, dan Redocly CLI 2.99.0 memvalidasi kontrak dengan telemetri dimatikan. openapi-typescript menyatakan peer TypeScript 5; `peerDependencyRules` mengizinkan TypeScript 6 karena generate, check drift, dan svelte-check lulus. Hapus pengecualian itu saat paketnya mendukung TypeScript 6.

**Client.** CSRF, envelope, dan error ditangani satu middleware di client.ts, sehingga csrf.ts dan envelope.ts dari rancangan awal tidak dibuat. Token hidup di closure tiap client agar tidak terbagi antar pengguna saat SSR. Wrapper `resources/` ditambahkan ketika ada pemanggil nyata.

**Default kontrak yang tidak dirinci PRD** (dapat diubah sebelum handler dibuat):

- Username 1–64 karakter tanpa spasi, nama tampilan 1–100, identifier dan email maksimal 254.
- Login, auth/me, dan change-password mengembalikan bentuk sesi yang sama, termasuk masa berlaku.
- Login gagal memakai 401 `INVALID_CREDENTIALS`, berbeda dari 401 `SESSION_INVALID` yang memicu login ulang. current_password salah memakai 422.
- Filter audit memakai tanggal WITA `from`/`to` inklusif.
- `/readyz` memakai bearer token khusus monitoring. PRD hanya menyebut "monitoring terotorisasi"; variabel secret-nya ditetapkan saat endpoint dibuat.

## ADR-006 — Bootstrap Supervisor dan password M1-05

Tanggal: 30 Desember 2026 WITA. Status: dipakai dan diuji pada PostgreSQL 17 lokal; Neon dan runtime Vercel dibuktikan pada M1-10.

**Argon2id.** `golang.org/x/crypto/argon2` dengan baseline OWASP pada PRD: 19 MiB, 2 iterasi, paralel 1, salt acak 16 byte, dan key 32 byte. Parameter tersimpan pada hash, sehingga dapat dinaikkan tanpa membatalkan password lama. Benchmark pada Apple M4: sekitar 17 ms dan 20 MB per hash. Angka ini bukan ukuran Vercel; ukur ulang pada M1-10 sebelum menaikkan parameter. Panjang 12–128 dihitung per code point; UTF-8 invalid ditolak dan password tidak dipotong atau dinormalisasi.

**Bootstrap.** CLI memakai `DATABASE_URL` dengan login runtime, bukan role pemilik, karena hak `marketing_app` sudah cukup. Transaksi mengunci baris `workspace_settings` lebih dahulu, lalu memeriksa bahwa belum ada akun. Baris yang sama direncanakan menjadi lock administrasi untuk guard Supervisor terakhir pada M1-07. Akun dan audit `user.bootstrap` di-commit bersama; actor audit null dan email tidak dicatat.

**Password awal dianggap sementara.** PRD mewajibkan penggantian temporary password tanpa menyebut password bootstrap secara khusus. Default yang dipakai: akun bootstrap juga `must_change_password=true`, karena operator CLI belum tentu pemilik akun. Pembatasan akses sampai password diganti ditegakkan backend pada M1-06.

**Test database.** `pnpm test:db` menjalankan package satu per satu (`-p=1`) karena role `marketing_app` berlaku untuk seluruh server PostgreSQL, sehingga migration paralel dapat bertabrakan.

## ADR-007 — Sesi, CSRF, dan rate limit M1-06

Tanggal: 30 Desember 2026 WITA. Status: dipakai dan diuji pada PostgreSQL 17 lokal; perilaku melalui proxy Vercel dibuktikan pada M1-10.

**Sesi.** Token acak 256 bit; database hanya menyimpan SHA-256. Cookie `__Host-um_session` dipakai di preview dan production, `um_session` hanya di development. Login ulang mencabut sesi browser yang sama; ganti password mencabut semua sesi akun. Login memeriksa ulang status akun dan hash di bawah lock sebelum membuat sesi, sehingga reset/deaktivasi bersamaan tidak menyisakan sesi baru.

**CSRF.** Token adalah HMAC token sesi dengan `CSRF_SECRET`, sehingga `auth/me` aman dipanggil dari beberapa tab. Mengganti secret itu membuat semua sesi harus masuk ulang.

**Rate limit.** Percobaan dihitung sebelum password diverifikasi agar percobaan paralel tidak melewati batas. Login: 5 per identifier dan 30 per IP; ganti password: 5 per akun; jendela dan cooldown 15 menit. Login sukses menghapus hitungan identifier. Batas per identifier memungkinkan orang luar menahan login akun yang username-nya diketahui selama 15 menit; ini konsekuensi baseline PRD.

**IP klien.** `X-Real-IP` hanya dipercaya bila `VERCEL_ENV` tersedia. Di belakang proxy web, semua pengguna mungkin terlihat dari IP proxy; diputuskan setelah perilaku header terbukti pada M1-10.

**Error.** Access log 5xx membawa `cause` berupa SQLSTATE atau jenis error, tanpa pesan. Request yang dibatalkan klien tidak lagi tercatat sebagai error server.

## ADR-008 — Administrasi akun M1-07

Tanggal: 30 Desember 2026 WITA. Status: dipakai dan diuji pada PostgreSQL 17 lokal.

**Lock.** Semua mutasi admin antre pada baris `workspace_settings`, lalu memeriksa ulang bahwa actor masih Supervisor aktif. Ini cukup untuk satu tim kecil dan membuat guard Supervisor terakhir, pemeriksaan replay, serta perubahan data berada dalam satu urutan.

**Idempotency.** Key dan fingerprint HMAC disimpan pada entri audit mutasi itu. Replay mengembalikan keadaan resource terkini, bukan salinan respons lama. Mutasi yang gagal tidak menyimpan key, sehingga boleh diulang dengan key yang sama.

**Audit.** Entri akun memuat username, nama, role, status, dan ada/tidaknya email; nilai email, password, dan hash tidak dicatat.

**Batas.** 20 mutasi admin per actor per 15 menit, termasuk replay. Nilai ini default implementasi karena PRD hanya meminta batas yang lebih ketat.

## ADR-009 — Web, proxy, dan CI M1-08/M1-09

Tanggal: 30 Desember 2026 WITA. Status: dipakai dan diuji lokal terhadap build production; proxy di Vercel dibuktikan pada M1-10.

**Tanpa SSR.** Semua halaman bergantung pada sesi, sehingga server web hanya mengirim kerangka kosong. Data pengguna tidak pernah dirender atau di-cache di server web, dan state sesi tidak dapat terbagi antar-request.

**Proxy SvelteKit, bukan rewrite Vercel.** Route `/api/v1/[...path]` meneruskan request ke `API_ORIGIN` environment itu. Rewrite di vercel.json bernilai tetap sehingga mudah memasangkan preview ke backend yang salah. Header dibatasi allowlist; header IP dari browser tidak diteruskan.

**CSP.** `script-src 'self'` dengan nonce SvelteKit; `style-src` masih mengizinkan inline karena toast dan dialog membutuhkannya.

**Dependency.** bits-ui (primitive dialog shadcn-svelte), @internationalized/date (peer bits-ui), @lucide/svelte, svelte-sonner, dan @playwright/test. mode-watcher tidak dipakai karena aplikasi hanya light mode.

**CI.** Empat job paralel memakai script yang sama dengan lokal. Action dikunci ke commit SHA. Gitleaks memeriksa seluruh riwayat; pengecualian hanya untuk tiga nilai palsu pada test Go.

## ADR-010 — Panjang password minimal 6

Tanggal: 30 Desember 2026 WITA. Status: keputusan pemilik produk; menggantikan minimal 12 pada ADR-006.

Pemilik produk meminta minimal 6 karakter karena aplikasi hanya dipakai dua orang. Konsekuensinya, password pendek atau berpola lebih mudah ditebak, dan username dapat diketahui orang lain. Perlindungan yang tersisa: 5 percobaan per identifier dan 30 per IP tiap 15 menit, Argon2id, serta pesan gagal yang seragam. Batas ini tidak menolong bila hash database bocor. Tidak ada pemeriksaan pola atau daftar password umum.

## ADR-011 — IP pengunjung melalui proxy

Tanggal: 30 Desember 2026 WITA. Status: terbukti pada preview Vercel (ADR-013).

Vercel menimpa `X-Forwarded-For`/`X-Real-IP`, sehingga API hanya melihat IP server web dan batas 30 login per IP akan dipakai bersama. Server web mengirim IP pengunjung lewat `X-UM-Client-IP` beserta `PROXY_SECRET`; API mempercayainya hanya bila rahasia cocok. Header bernama sama dari browser dibuang oleh allowlist proxy. Ini menggantikan bagian IP klien pada ADR-007.

## ADR-012 — Paket entry untuk builder Go Vercel

Tanggal: 30 Desember 2026 WITA. Status: terbukti pada preview Vercel (ADR-013).

Builder Go Vercel mengganti nama module menjadi `handler`, sehingga `api/index.go` tidak boleh mengimpor `internal/` langsung. Paket tipis `apps/api/entry` membuka `app.FromEnvironment` untuk adapter tersebut. Deploy dikirim dari salinan `git archive HEAD`, bukan folder kerja, agar `.tools/` dan `.cache/` tidak ikut terunggah.

## ADR-013 — Hasil spike Vercel/Neon, batas, dan biaya

Tanggal: 30 Desember 2026 WITA. Status: terbukti pada preview; pilihan paket production terbuka (DEC-002).

**Topologi.** Dua project Vercel di region `sin1`: `unggulmart-marketing-web` (adapter Vercel SvelteKit) dan `unggulmart-marketing-api` (Go serverless lewat `api/index.go`). Neon Singapura PostgreSQL 17, branch `preview` terpisah dari `main`. Deployment pertama tiap project wajib berlabel Production, sehingga dipasang tanpa env: API menjawab 503 dan tidak mengenal database. Preview terkunci Vercel Authentication; server web menembusnya ke API dengan `API_BYPASS_SECRET`. Git belum dihubungkan ke Vercel; deploy masih manual.

**Terbukti di preview.** Path bertingkat, query, dan body; cookie `__Host-um_session` tanpa Domain; penolakan tanpa CSRF/Origin langsung dan lewat proxy; IP pengunjung sama lewat web dan API, dan header palsu diabaikan. Versi terpasang mengikuti ADR-003.

**Kecepatan.** Dari satu laptop, delapan sampel: `auth/me` median 114 ms, login 230 ms, jadi hash Argon2id dan query login menambah sekitar 115 ms. Lima login bersamaan selesai dalam 0,8 detik. Ini indikasi, bukan load test; parameter Argon2id tidak diubah.

**Pooling.** Runtime memakai endpoint pooled dengan maksimal 3 koneksi per instance; migration memakai koneksi direct.

**Batas dan biaya**, menurut dokumentasi resmi [fungsi](https://vercel.com/docs/functions/limitations), [cron](https://vercel.com/docs/cron-jobs/usage-and-pricing), [Pro](https://vercel.com/docs/plans/pro-plan), dan [Neon](https://neon.com/docs/introduction/plans) pada tanggal ini:

| Layanan | Gratis | Berbayar |
|---|---|---|
| Vercel | Hobby $0; hanya pribadi/nonkomersial; fungsi 2 GB/300 detik; cron sekali sehari, bisa meleset dalam jam yang dijadwalkan | Pro $20/bulan termasuk satu seat deploy dan kredit pemakaian $20; seat deploy tambahan $20/bulan; cron sampai tiap menit |
| Neon | $0; 100 CU-hour, 1 GB, transfer 5 GB per project; restore 6 jam | Launch tanpa biaya minimum: $0,106/CU-hour, $0,35/GB-bulan |

Body request dibatasi 4,5 MB. Pemilik meminta tanpa biaya; Hobby dipakai untuk uji coba. Reminder M5 membutuhkan jadwal lebih rapat dari cron Hobby, sehingga paket atau scheduler lain harus diputuskan sebelum production.

**PWA.** Belum dibangun; service worker mengikuti M6 dan tidak diuji pada spike ini.

## ADR-014 — Task dan penyelesaian langsung M2

Tanggal: 30 Desember 2026 WITA. Status: dipakai; diuji lokal, CI, dan preview.

**Kontrak mutasi.** Setiap mutasi checklist dan link mengembalikan Task lengkap agar UI langsung memegang versi terbaru. Komentar tidak menaikkan versi. Perubahan tanpa beda nilai juga tidak menaikkan versi.

**Override Supervisor.** Perubahan pada tugas orang lain wajib beralasan. Alasan arsip/pulihkan sekaligus menjadi alasan override. DELETE tidak memakai body, sehingga alasan dikirim percent-encoded lewat `X-Admin-Override-Reason` dan versi lewat `If-Match`.

**Concurrency.** Advisory lock per aktor dan key menahan replay bersamaan. Penunjukan PIC dan deaktivasi akun mengunci baris pengguna yang sama. Deadlock dipetakan ke VERSION_CONFLICT agar klien memuat ulang.

**UI.** Tombol berasal dari `allowed_actions`, dan drag papan memanggil aksi yang sama. Kartu baru berpindah setelah server menyetujui. Filter tersimpan di URL. Saat konflik, isian pengguna dipertahankan dan nilai server ditampilkan di sampingnya. Drag memakai fitur bawaan browser tanpa dependency; di layar sentuh tersedia tombol.

**Ditunda.** Kolom reviewer dan requires_review sudah ada di schema, tetapi belum dibuka API sampai M3, termasuk Reopen (lihat ADR-016). Inbox penugasan sudah ditulis; halamannya hadir di M6.

## ADR-015 — File pekerjaan di Google Drive pemilik

Tanggal: 31 Desember 2026 WITA. Status: dipakai; jalur putar video diganti ADR-017.

**Izin.** Client OAuth Personal mode tipe Desktop dan scope `drive.file`: aplikasi hanya melihat file buatannya. `pnpm drive:auth` menulis kunci ke file privat di luar repository. Preview dan production memakai izin dan folder terpisah.

**Alur.** API membuat sesi unggah resumable, lalu browser mengirim potongan langsung ke Google sehingga batas body Vercel 4,5 MB tidak berlaku. Untuk melihat file, API membaca Drive maksimal 4 MiB per permintaan dan server web menyambungnya menjadi satu respons, dengan satu potongan diambil di depan.

**Hasil uji** dari satu laptop, video 1080p 14 Mbps sebesar 524.712.474 byte:

| Uji | Hasil |
|---|---|
| Unggah dari Chrome | 740 detik, setara ±5,7 Mbps; dibatasi koneksi laptop |
| TCP diputus pada 12,6 MB | Lanjut dari byte 12.320.768; header `Range` pada 308 terbaca browser |
| Mulai putar | Chrome ±1 detik; WebKit 2,6 detik |
| Geser | Chrome 1,7 detik; WebKit 2,3–3,6 detik |
| Jeda 68 detik dengan batas fungsi 60 detik | Kedua browser meminta ulang dan melanjutkan |
| Transfer lewat Vercel | ±2 MB/detik; koneksi laptop sendiri 2,3 MB/detik |
| Satu potongan 4 MiB dari Drive | 570–795 ms di fungsi |

`files.generateIds`, `about.get`, dan `Range` dengan `alt=media` bekerja memakai `drive.file`. Mengambil empat potongan sekaligus tidak lebih cepat pada koneksi ini.

**Belum terbukti.** Masa berlaku refresh token Personal mode lebih dari 7 hari; Safari di iPhone, dilewati atas permintaan pemilik; pemakaian transfer paket Vercel, karena setiap tontonan melewati Vercel sebesar data yang diputar.

## ADR-016 — Tipe tugas, review, dan pembersihan file

Tanggal: 31 Desember 2026 WITA. Status: dipakai.

**Review wajib dihitung, bukan disimpan.** Kewajiban berasal dari tipe tugas dan role PIC saat aksi dilakukan. Kolom `requires_review` dihapus agar tidak ada sakelar yang bisa berbeda dari aturan. Akibatnya, mengganti PIC atau role langsung mengubah jalur selesai. Constraint database tidak dapat memeriksa aturan ini; service yang menegakkannya di dalam transaksi.

**Putaran final.** Trigger database menolak perubahan atau penghapusan putaran yang sudah diputuskan. Catatan revisi dan alasan batal disimpan di putaran, bukan sebagai komentar, sehingga aturan edit/hapus komentar tidak dapat mengubah keputusan.

**Tiga penanda file.** `removed_at` untuk file yang dihapus atau diganti dan tidak tampil lagi; `expired_at` untuk video yang kedaluwarsa tetapi namanya tetap tampil; `purged_at` setelah file benar-benar hilang dari Drive. Google tidak pernah dipanggil di dalam transaksi database.

**Pembersihan.** Vercel Cron memanggil API sekali sehari sekitar 03.00 WITA, batas paket Hobby. Satu panggilan memproses paling banyak 100 file dan berhenti pada batas waktu request; sisanya menyusul hari berikutnya. Cron hanya berjalan di production; di preview endpoint dipanggil manual.

**Unggah dan unduh panjang.** Unggahan yang terhenti menyimpan sesinya dan dapat dilanjutkan selama halaman terbuka; aksi status dikunci sampai unggahan selesai atau dibatalkan. Fungsi Vercel berhenti setelah 300 detik, sehingga file dikirim dengan ETag dari ID file. Uji lokal dengan server yang memutus koneksi: Chrome melanjutkan dari byte terakhir bila ada ETag dan mengulang dari nol tanpa ETag. Unduhan lebih dari 300 detik di Vercel belum diuji.

**Batas yang diketahui.** Staff masih dapat memilih tipe Lainnya untuk pekerjaan yang sebenarnya konten. File yang dihapus tetap memakai ruang Drive sampai pembersihan berikutnya. File di Drive tidak termasuk backup database.

## ADR-017 — Video diputar langsung dari Google Drive

Tanggal: 31 Desember 2026 WITA. Status: dipakai; menggantikan jalur putar video pada ADR-015.

**Alasan.** Paket Vercel Hobby memberi 10 GB Fast Origin Transfer per bulan. Uji putar video 500 MB menghabiskan 16,76 GB dalam satu hari, karena satu kali tonton memakai sekitar dua kali ukuran video. Kuota itu berlaku untuk seluruh proyek dalam tim.

**Keputusan.** Setelah isi video lolos pemeriksaan, API memberi izin `anyone`/`reader` tanpa dapat dicari, hanya pada file itu. Halaman tugas menampilkan pemutar Google Drive, dan API menolak mengirim isi video. Gambar dan dokumen tetap privat lewat server.

**Pilihan lain.** Cloudflare R2 menjaga video tetap privat, tetapi memerlukan metode pembayaran yang tidak dimiliki pemilik. Izin per akun Google memerlukan email setiap pengguna, sedangkan aplikasi hanya memakai username. Membuka satu folder ikut membuka dokumen.

**Akibat.** Siapa pun yang memegang tautan dapat menonton tanpa login sampai video dihapus. Video yang dihapus atau diganti baru hilang pada pembersihan harian berikutnya. Menonaktifkan akun tidak mencabut tautan yang sudah disalin.

**Hasil uji.** Video 10 detik berukuran 2,5 MB diputar di Chrome tanpa login, baik di halaman Drive maupun di dalam iframe dengan CSP aplikasi, dan dapat diunduh. Google memerlukan sekitar 2,5 menit untuk memprosesnya sebelum dapat diputar.

**Belum terbukti.** Lama proses untuk video besar, pemutaran di HP, dan browser yang memblokir isi pihak ketiga.

## ADR-018 — Event dan kalender

Tanggal: 31 Desember 2026 WITA. Status: dipakai.

**Riwayat event di `audit_logs`.** Event memakai tabel audit yang sama dengan administrasi, ditandai `event_id`. Halaman audit Supervisor hanya menampilkan baris tanpa `event_id`; riwayat event tampil di halaman event. Feed "Aktivitas tim terbaru" di Beranda tetap hanya berisi aktivitas tugas.

**Satu transaksi mutasi.** Serialisasi key idempotency, pemeriksaan ulang akun, dan penanganan deadlock dipindahkan ke `command.Transact` agar tugas dan event memakai jalur yang sama.

**Arah dependensi.** Package `events` memakai tipe dari `tasks`. Sebaliknya `tasks` hanya membaca tabel `calendar_events` lewat SQL, untuk label event dan event terdekat di Beranda.

**FullCalendar 7.** Paket `fullcalendar` 7.2.0 (MIT) dengan tampilan bulan dan minggu standar. Versi ini memerlukan `temporal-polyfill`. Tombol navigasi memakai komponen aplikasi, dan bulan, tampilan, serta filter disimpan di URL. Geser event dengan mouse tidak diaktifkan.

**Tanggal Hijriyah.** Dihitung backend dengan rumus dan selalu berlabel perkiraan; lihat [CALENDAR-DATA.md](CALENDAR-DATA.md). Keputusan memakai referensi Kementerian Agama menunggu DEC-003.

**Menu di HP.** Menu bawah memuat Beranda, Tugas, Kalender, dan Profil. Pengguna dan Pengaturan dibuka Supervisor dari Profil karena enam label tidak muat.

**Batas yang diketahui.** Event arsip dengan PIC nonaktif baru dapat dipulihkan setelah akunnya aktif lagi. Pilihan event di form tugas memuat paling banyak 100 event yang belum berakhir lebih dari 30 hari.
