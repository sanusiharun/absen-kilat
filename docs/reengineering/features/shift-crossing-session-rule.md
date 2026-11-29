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

Konsekuensi pengujian: setiap aturan di atas wajib punya tes yang memakai DB nyata (bukan fake),
terutama skenario dua shift malam berturut-turut, transisi sesi malam → shift biasa, dan pembacaan
ulang setelah check-out.
