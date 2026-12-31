# Data kalender Hijriyah

Status per 31 Desember 2026 WITA: **aplikasi hanya memakai hitungan rumus**. Belum ada dataset resmi, sehingga folder `calendar-data/` belum dibuat.

## Yang dipakai sekarang

| Hal | Nilai |
|---|---|
| Metode | Tabular civil: siklus 30 tahun, bulan 30 dan 29 hari bergantian |
| Metadata API | `source=calculated`, `source_version=tabular-civil`, `is_estimate=true` |
| Kode | `apps/api/internal/events/hijri.go` |
| Label di layar | "Hijriyah perkiraan" beserta keterangan bisa berbeda sehari dan bukan jadwal ibadah |
| Pemeriksaan | Cocok dengan kalender `islamic-civil` ICU untuk 36.525 hari, 1 Januari 2000 sampai 31 Desember 2099 |

Tanggal event dan tugas selalu disimpan sebagai Masehi. Mengganti sumber Hijriyah tidak menggeser jadwal.

## Beda yang sudah terlihat

Menurut berita, 1 Muharam 1448 H jatuh pada 16 Juni 2026, sedangkan rumus menghasilkan 17 Juni 2026. Ini contoh perkiraan yang berbeda sehari; berita itu tidak dipakai sebagai data.

## Bila memakai referensi Kementerian Agama

1. Unduh PDF asli dari situs Kementerian Agama. Salinan dari pihak lain tidak dipakai: satu PDF yang beredar sebagai kalender Kemenag ternyata almanak organisasi lain.
2. Catat di dokumen ini: URL, tanggal akses, hash SHA-256, dan cakupan tanggal Masehi.
3. Simpan tanggal awal setiap bulan Hijriyah di `calendar-data/`, lalu uji terhadap PDF.
4. Tanggal di luar cakupan tetap memakai rumus dan berlabel perkiraan.
