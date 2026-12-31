# Rancangan — Review dan File Hasil Kerja

Tanggal: 31 Desember 2026 WITA. Status: **disetujui pemilik produk** pada tanggal yang sama, dengan perubahan aturan komentar.

Tanda *(usulan)* berarti pilihan perancang; pemilik menyetujui rancangan ini secara keseluruhan. Selebihnya berasal langsung dari pemilik.

## Tujuan

Tim marketing Unggulmart bekerja dengan file, bukan link: video untuk konten, gambar untuk flyer, Excel/Word/gambar untuk dokumen seperti rekap like. Aplikasi harus berjalan seperti GitHub untuk pekerjaan itu: buat tugas, tunjuk orang, kerjakan, minta review, lalu disetujui atau diminta revisi.

Alasan utamanya: konten dan flyer dilihat publik, sehingga tidak boleh selesai sebelum melewati Supervisor.

**Berhasil bila** Staff dapat mengirim video dari aplikasi, Supervisor menontonnya di aplikasi yang sama, lalu menyetujui atau meminta revisi, tanpa WhatsApp dan tanpa membuka Google Drive.

**Bukan tujuan:** arsip video, edit file di aplikasi, banyak reviewer per tugas, posting otomatis ke media sosial, dan file di komentar.

**Gagal bila** Staff dapat menyelesaikan konten tanpa persetujuan, file bisa dibuka tanpa login, atau penyimpanan terus membengkak.

## Tipe tugas

| Tipe | File yang diterima | Batas *(usulan)* |
|---|---|---|
| Konten | MP4, MOV | 1 video, maksimal 1 GB |
| Flyer | PNG, JPG, WebP | 10 file, masing-masing 25 MB |
| Dokumen | XLSX, DOCX, PDF, PNG, JPG, WebP | 10 file, masing-masing 25 MB |
| Lainnya *(usulan)* | Tidak ada | — |

- Tipe dipilih saat membuat tugas. Tugas lama menjadi Lainnya.
- Tipe hanya dapat diganti saat tugas belum punya file. Mengganti Konten atau Flyer menjadi tipe lain hanya boleh dilakukan Supervisor, supaya aturan review tidak dapat dihindari *(usulan)*.
- Format Office lama (XLS, DOC) dan file bermakro ditolak *(usulan)*.
- Link hasil pekerjaan dihapus dari aplikasi. Data link yang ada hanya data contoh pada preview.

## Siapa yang boleh menyelesaikan

| Tugas | Jalur selesai |
|---|---|
| Konten/Flyer dengan penanggung jawab Staff | Wajib disetujui Supervisor. Tidak dapat dimatikan |
| Konten/Flyer dengan penanggung jawab Supervisor | Langsung selesai, atau minta review |
| Dokumen dan Lainnya | Langsung selesai, atau minta review |

- Aturan dihitung server dari tipe tugas dan role penanggung jawab saat itu. Tidak ada sakelar "wajib review" per tugas, sehingga kolom `requires_review` yang belum pernah dipakai dihapus.
- Pada jalur wajib, reviewer harus Supervisor aktif. Pada jalur sukarela, reviewer boleh pengguna aktif mana pun selain penanggung jawab. Staff boleh mereview pekerjaan Supervisor.
- Tidak ada yang dapat menyetujui pekerjaannya sendiri.
- Meminta review untuk Konten, Flyer, dan Dokumen membutuhkan minimal satu file. Penyelesaian langsung tidak mewajibkan file *(usulan)*.

## Alur

```
Belum Dimulai → Dikerjakan → Menunggu Review → Selesai
                    ↑               │
                    └─ Minta Revisi ┘
```

1. Penanggung jawab menekan Mulai, mengunggah file, memilih reviewer, lalu **Minta Review**.
2. Selama Menunggu Review, isi tugas dan file terkunci. Komentar tetap boleh. Pembuat, penanggung jawab, atau Supervisor dapat membatalkan review dengan alasan.
3. Reviewer menekan **Setujui** (tugas Selesai) atau **Minta Revisi** (catatan wajib, tugas kembali Dikerjakan).
4. Setiap permintaan berikutnya menjadi kiriman baru: Kiriman ke-1, ke-2, dan seterusnya. Catatan dan keputusan lama tetap terlihat.
5. Tugas Selesai dapat dibuka kembali dengan alasan. Bila wajib review, tugas itu harus disetujui lagi.

Bila ada beberapa Supervisor, pengirim memilih salah satu. Bila hanya satu, pilihan terisi otomatis.

Konflik versi, percobaan ulang, dan dua keputusan bersamaan mengikuti aturan PRD §16 yang sudah ada.

## Tampilan

```
TASK-12 · Reels promo Januari      [Menunggu Review]
Penanggung jawab: Alvin    Reviewer: Sultan
┌─────────────────────┐
│     ▶  video        │  Kiriman ke-2
└─────────────────────┘
[ Unduh ]
Kiriman ke-1 · Minta Revisi: "Logonya kekecilan"
[ Setujui ]   [ Minta Revisi ]
```

- Video dan gambar tampil langsung. Dokumen hanya diunduh *(usulan)*.
- Tombol Unduh selalu ada karena sebagian video MOV dari iPhone tidak dapat diputar semua browser.
- Unggahan menampilkan persentase, dapat dibatalkan, dan dapat dilanjutkan setelah koneksi putus selama halaman masih terbuka.
- Beranda menampilkan daftar **Perlu dicek**. Papan mendapat kolom Menunggu Review. Notifikasi ke HP tetap di M6.

## Komentar

Permintaan pemilik: komentar dapat diubah atau dihapus seperti di GitHub. Rinciannya *(usulan)*:

- Penulis dapat mengubah dan menghapus komentarnya sendiri. Supervisor dapat menghapus komentar siapa pun, tetapi tidak mengubah tulisan orang lain.
- Komentar yang diubah berlabel "diedit" beserta waktunya. Komentar yang dihapus hilang dari daftar.
- Riwayat tugas mencatat siapa yang mengubah atau menghapus dan kapan, tanpa menyimpan isi lama.
- Catatan pada Minta Revisi adalah bagian dari keputusan review, sehingga tidak dapat diubah atau dihapus.
- Tugas yang diarsipkan hanya dapat dibaca.

## Umur file

- Video dihapus 7 hari setelah tugas Selesai atau diarsipkan *(angka usulan, sudah disampaikan)*. Riwayat, nama file, dan keputusan tetap ada.
- Pada revisi, video lama dihapus setelah video pengganti berhasil diunggah.
- Gambar dan dokumen disimpan terus sampai dihapus pengguna yang berhak.
- Tugas yang dibuka kembali sebelum 7 hari membatalkan penghapusan. Setelahnya, video harus diunggah ulang.
- Penghapusan dijalankan jadwal harian dan aman bila terlambat atau dijalankan dua kali. Kegagalan dicoba lagi keesokan harinya.

## Penyimpanan

File disimpan di Google Drive milik pemilik. Database hanya menyimpan catatan file: nama, jenis, ukuran, pengunggah, dan status.

- Izin Google dibatasi ke `drive.file`: aplikasi hanya melihat file yang dibuatnya sendiri.
- Kunci akses Drive hanya ada di server API. Preview dan production memakai izin dan folder terpisah.
- **Kirim:** server memeriksa hak dan jenis file, membuka sesi unggah Drive, lalu browser mengirim potongan file langsung ke Google. Setelah selesai, server memeriksa ukuran dan isi awal file sebelum file dianggap sah.
- **Lihat:** file tetap privat di Drive. Browser meminta potongan kecil lewat aplikasi, dan server memeriksa sesi login pada setiap potongan. Tidak ada link publik.
- File yang bukan gambar atau video selalu dikirim sebagai unduhan agar tidak dijalankan browser.
- Bila Drive tidak tersedia, tugas dan riwayat tetap berjalan; hanya bagian file yang menampilkan pesan gangguan.
- Aplikasi memeriksa sisa ruang Drive sebelum unggahan dan menolak dengan pesan jelas bila tidak cukup.

## Pilihan yang dipertimbangkan

| Pilihan | Kelebihan | Kekurangan |
|---|---|---|
| **Google Drive pemilik (dipilih)** | Kapasitas 5 TB, tanpa langganan baru | Perlu izin OAuth; bergantung pada satu akun; paket dapat berakhir |
| Cloudflare R2 | Paling cocok untuk unggah dan putar video; gratis 10 GB | Perlu langganan; kelebihan ditagih |
| Vercel Blob | Paling mudah dipasang | Gratis 1 GB; bila terlampaui akses diblokir 30 hari |

Pemilik memilih Drive karena sudah memiliki kapasitasnya dan akun itu miliknya sendiri.

## Uji coba sebelum membangun

Dua hal belum terbukti dan diuji lebih dahulu di preview dengan kode sekali pakai:

1. Browser dapat mengirim video 500 MB langsung ke Drive dan melanjutkan setelah koneksi putus.
2. Video dapat diputar dan digeser lewat potongan dari Vercel, di Chrome dan Safari iPhone.

**Lulus** bila video mulai diputar dalam 5 detik pada koneksi yang dicatat dan unggahan tidak perlu mengulang dari awal. Bila gagal, penyimpanan diganti ke R2; aturan dan tampilan di dokumen ini tidak berubah. Pemakaian transfer paket Vercel ikut dicatat.

## Yang perlu dilakukan pemilik

1. Membuat izin aplikasi di Google Cloud dengan akun Drive tersebut, lalu menyetujuinya. Langkahnya dipandu; password tidak dibagikan.
2. Status izin harus "In production"; pada status "Testing" akses berakhir setiap 7 hari.
3. Mencoba memutar satu video di iPhone.

## Risiko

- Paket Drive promosi berakhir pada waktunya, lalu kapasitas kembali 15 GB. Pemakaian aplikasi kecil karena video dihapus, tetapi file lain di akun itu ikut menghabiskan ruang.
- Akun Google terkunci berarti semua file tidak dapat dibuka. Gambar dan dokumen di Drive tidak termasuk backup database.
- Staff tetap dapat memilih tipe Lainnya untuk pekerjaan yang sebenarnya konten. Tipe terlihat di daftar tugas, tetapi sistem tidak dapat menebak isinya.

## Perubahan pada aturan lama

Setelah rancangan ini disetujui, dokumen berikut diubah:

- **PRD:** larangan upload file dan link sebagai hasil kerja dicabut; review Konten/Flyer milik Staff menjadi wajib oleh Supervisor; sakelar Requires Review dihapus.
- **PRD §5.1 dan OQ-10:** komentar append-only diganti aturan pada bagian Komentar.
- **AGENTS.md:** aturan "upload mengikuti pembatasan PRD", "jangan mengubah review menjadi approval hierarkis wajib", dan "`requires_review` default OFF" disesuaikan.
- **TODO, ARCHITECTURE, openapi.yaml, dan ADR:** M3 mencakup tipe tugas, file, dan review.

Dua kebijakan M2 yang masih menunggu konfirmasi ikut ditetapkan bersama rancangan ini:

- Semua checklist harus dicentang sebelum tugas selesai atau diajukan untuk review.
- Semua pengguna aktif boleh berkomentar. Komentar dapat diubah dan dihapus seperti dijelaskan pada bagian Komentar.

## Diserahkan kepada pelaksana

Bentuk tabel dan endpoint, ukuran potongan, library Google atau HTTP langsung, serta susunan komponen. Semua mengikuti pola proyek: aturan di backend, `allowed_actions`, transaksi, idempotency, dan uji pada PostgreSQL.
