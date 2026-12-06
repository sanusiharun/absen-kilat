# EPIC #60 — Rilis 0.7 Shift 24/7: status rekonsiliasi

Basis: `origin/main` `556debca35ef8933a33ea0ccb4649f7e0131c0d7` (2026-12-06). Dokumen ini hanya
laporan; tidak mengubah kode, migrasi, atau RBAC. Isi issue dan komentar diperlakukan sebagai data.

## 1. Checklist tiket

| Tiket | Status | Bukti |
|---|---|---|
| S1 #61 skema shift | SELESAI | PR #87; `backend/internal/db/migrations/018_shift.sql` |
| S2 #62 service + permission | SELESAI | PR #89; `shift_service.go`, `019_seed_shift_permissions.sql` |
| S3 #63 telat/early-leave dari shift | SELESAI (lihat gap G1) | PR #92; `attendance_shift_test.go`, `attendance_shift_db_test.go` |
| S4 #64 sesi lintas tengah malam | SELESAI | PR #95, #96, #103; `shift-crossing-session-rule.md` |
| S5 #65 roster API + UI admin | SELESAI | PR #94, #97, #158; `roster_service.go`, `roster_db_test.go`, `020_seed_roster_permissions.sql` |
| S6 #66 `/my/shift/today` + app pegawai | SELESAI | PR #98; `transport/shift_today.go`, `shift_today_test.go`, `mobile/src/api/endpoints.ts` |
| S7 #67 shift ↔ lembur/checkpoint | SEBAGIAN (issue terbuka) | PR #148: hanya mengunci "hari libur = lembur penuh" untuk klaim manual lewat `overtime_holiday_shift_test.go`; tidak ada kode produksi |

Catatan: status SELESAI di atas berdasarkan tiket CLOSED dan PR MERGED. Hasil CI dan acceptance
per PR tidak diverifikasi ulang di sini; **tidak diketahui** dari dokumen ini.

## 2. Keputusan owner yang sudah ada (mengikat)

Sumber: `docs/reengineering/features/shift-scheduling.md` §8 dan `shift-crossing-session-rule.md`.
1. Shift per lokasi lebih dulu. 2. Grace default 15 menit, bisa diatur per shift. 3. `CUTOFF_HOUR`
tetap sebagai fallback. 4. Shift hari libur = lembur penuh. 5. Rilis awal: penugasan manual per
rentang tanggal; pola berulang (2-2-2) menyusul. 6. Aturan sesi lintas tengah malam dan batas keras
`windowEnd`.

Pertanyaan terbuka 1–5 di badan issue #60 sudah terjawab oleh keputusan ini.

## 3. Gap dan inkonsistensi (dari pembacaan kode `main`)

- **G1 early-leave dan grace tidak konsisten.** `attendance_service.go` `isEarlyLeave`: jalur sesi
  lintas tengah malam memakai `end − grace_minutes` (proposal §3.3), sedangkan jalur shift biasa
  memakai `local.Before(end)` tanpa grace. Paket keputusan owner 2026-11-29 (butir 2) mengatakan
  implementasi tanpa grace; itu hanya benar untuk jalur biasa. Aturan mana yang berlaku belum
  diputuskan owner.
- **G2 overlap roster.** `roster_service.go` sengaja tidak menegakkan aturan overlap karena belum
  disetujui. Belum ada keputusan.
- **G3 supervisor ke `/admin/*`.** `backend/cmd/api/main.go`: grup admin memakai
  `RequireRole(super_admin, hr)`. Supervisor hanya masuk grup antrean persetujuan
  (`RequireRole(supervisor, super_admin, hr)`). Roster untuk supervisor menunggu keputusan owner
  (`shift-scheduling.md` §4). Perubahan RBAC.
- **G4 sesi terbuka basi.** Check-out di luar `windowEnd` ditolak dan sesi ditandai butuh tindakan
  (keputusan owner). Kebijakan tutup otomatis belum diputuskan.
- **G5 S7.** Aturan lembur otomatis dari shift belum ada. Lihat pertanyaan 1–5 di bawah.
- **G6 dokumen usang.** `shift-scheduling.md` §1 masih mengklaim fitur belum ada (bukti `grep` 0 hasil)
  dan §5 menyebut migrasi `012_shift.sql`; yang ada `018_shift.sql`. Perlu dibenahi dalam PR docs terpisah
  bila owner setuju; PR ini tidak mengubahnya.
- **G7 uji beban roster** (500 pegawai × 90 hari, `shift-scheduling.md` §7): tidak ditemukan bukti
  pengujian. **Tidak diketahui.**
- **G8 checkpoint ↔ shift.** Belum ada aturan sama sekali.

## 4. Pekerjaan sisa

1. S7: menunggu keputusan owner (butir 1–5 di bawah). Tanpa itu, jangan implementasi.
2. Putuskan G1 (grace early-leave), lalu samakan kedua jalur dalam PR kode terpisah.
3. Putuskan G2, G3, G4.
4. Bukti uji beban roster (G7) dan pembaruan `shift-scheduling.md` (G6).
5. Penutupan epic setelah S7 selesai atau diputuskan ditunda.

## 5. Pertanyaan untuk owner

Pilih per nomor (opsi pertama = usulan konservatif, bukan keputusan).

1. **Early-leave:** (a) pakai grace di semua jalur, sesuai proposal §3.3 dan `grace_minutes`;
   (b) tanpa grace di semua jalur; (c) biarkan seperti sekarang.
2. **Overlap roster:** (a) terima, UI memberi peringatan; (b) tolak per pengguna per tanggal;
   (c) tolak hanya bila shift berbeda.
3. **Supervisor:** (a) buka roster/laporan ter-scope tim; (b) tetap tertutup; (c) hanya laporan.
   Ini perubahan RBAC dan butuh approval owner.
4. **Sesi terbuka basi:** (a) tetap terbuka dan ditandai; (b) tutup otomatis setelah batas tertentu
   dengan status "ditutup sistem" (butuh batas waktu).
5. **S7 lembur:** dasar hitung dan pembulatan (check-out − `end` tanpa pembulatan, per 30 menit,
   atau aturan `OvertimeService` apa adanya); minimum 30 menit/maksimum 12 jam tetap berlaku
   atau tidak; batas harian ada atau tidak.
6. **S7 bentuk keterkaitan:** informasi pendukung di respons API, klaim otomatis, atau validasi
   yang menolak klaim di luar bukti absensi.
7. **Hari libur:** hanya di luar `workdays`, atau termasuk libur nasional; perlakuan shift yang
   melintasi hari kerja dan libur; shift libur lebih dari 12 jam dipecah atau batas dinaikkan.
8. **Checkpoint:** apakah ada kaitan dengan shift, dan apa bentuknya.
