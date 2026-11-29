# Aturan sesi shift lintas tengah malam (keputusan owner 2026-11-29)

Keputusan ini mengikat implementasi S4 (EPIC #60 / issue #64) dan setiap perubahan berikutnya
pada perhitungan absensi berbasis shift.

1. **Satu sesi per tanggal lokal MULAI shift.** `attendance.date` = tanggal mulai shift
   (proposal `shift-247-s1s2` §3 aturan 4).
2. **Jendela sesi:**
   - `windowStart = start − 2 jam`
   - `windowEnd = min(end + 2 jam, start shift lintas tengah malam BERIKUTNYA)` bila ada shift
     lintas tengah malam pada hari berikutnya; jika tidak ada, `end + 2 jam`.
3. **Atribusi baris ditentukan oleh CHECK-IN.** Baris check-in dan check-out dipasangkan ke sesi
   tempat check-in-nya berada. Check-out tanpa check-in pada sesi itu TIDAK dipasangkan
   (ditolak sebagai check-out tanpa check-in).
4. **Sesi ditutup saat check-out tersimpan.** Setelah sesi ditutup, baris pada tanggal-tanggal
   berikutnya kembali diatribusikan ke hari kalender masing-masing (bukan diserap sesi malam).
5. **Jendela bertumpang tindih** (shift sangat panjang, mis. 22:00–21:00): check-out pada jam
   selesai tetap milik sesi asal. Prioritas pencocokan: (a) sesi yang punya check-in belum
   berpasangan check-out, lalu (b) sesi yang jarak `start`-nya paling dekat dengan baris tersebut.
6. **Fallback tidak berubah**: tanpa penugasan shift, shift nonaktif, penugasan ganda, atau data
   shift gagal dibaca ⇒ perilaku lama (`CUTOFF_HOUR`, default 9). `CUTOFF_HOUR` tidak dihapus.
7. **Status tetap tidak menyimpan `early_leave`**: kolom `attendances.status` dibatasi
   `CHECK (status IN ('on_time','late'))` oleh migrasi 001; early-leave adalah flag turunan
   (`Attendance.EarlyLeave`) yang dihitung memakai sesi asal baris check-out.

## Klarifikasi batas jendela (keputusan owner, 2026-11-29)

Batas `windowEnd` bersifat **mengikat dan keras** — bukan sekadar preferensi pencocokan:

- Check-out yang jatuh **di luar** `windowEnd` **TIDAK dipasangkan** ke sesi asal. Contoh baku:
  shift 22:00–06:00, check-in 22:05, check-out **08:30** (`windowEnd = 08:00`) ⇒ check-out ditolak
  sebagai pasangan; sesi tetap **terbuka** dan **ditandai butuh tindakan** (tidak ditutup diam-diam,
  tidak menyerap baris tanggal berikutnya).
- Alasan: tanpa batas keras, check-out berhari-hari kemudian akan masuk ke sesi lama dan merusak
  atribusi hari kalender berikutnya (melanggar aturan 3 dan 4).
- Konsekuensi pengujian wajib (DB nyata): (a) check-out 06:10 (dalam jendela) → pasangan utuh di
  tanggal anchor; (b) check-out 08:30 (lewat jendela, sesi terbuka) → **ditolak** dan sesi tetap
  terbuka + bertanda; (c) pembacaan tanggal setelahnya tidak menampilkan baris sesi malam.
- Reviewer: nilailah implementasi terhadap teks aturan ini, bukan terhadap preferensi lain. Temuan
  yang menuntut pemasangan di luar `windowEnd` bertentangan dengan keputusan owner dan bukan blocker
  yang sah.

Konsekuensi pengujian: setiap aturan di atas wajib punya tes yang memakai DB nyata (bukan fake),
terutama skenario dua shift malam berturut-turut, transisi sesi malam → shift biasa, pembacaan
ulang setelah check-out, dan batas `windowEnd` di atas.
