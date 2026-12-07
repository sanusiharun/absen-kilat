# attendance
Status: DISCOVERY / unapproved. Baseline c85edc9a96c637037f16e838592a6016902670c9.
## Source inventory
- backend/internal/service/attendance_service.go
- backend/internal/transport/attendance_handler.go
- backend/internal/repo/attendance_repo.go
## Required discovery
Document actors, permissions, trigger, normal and alternative flows, validation, persistence, API request/response/error contracts, privacy, UI and test evidence. Verify actual behavior against source and tests; distinguish observed from desired. Business rules and acceptance scenarios remain TBD until reviewed. No implementation authorization.

---

## Discovery 2026-11-27 (P0, read-only)

Sumber: main `c85edc9a96c637037f16e838592a6016902670c9`.

### API (observed)
- `POST /attendance`, `GET /attendance`, `GET /attendance/today`, `GET /attendance/{id}`
  — `backend/internal/transport/attendance_handler.go:45-48`.
- Override admin: `PATCH /admin/attendance/{id}` (`admin_handler.go:69`), service
  `admin_service.go:772` mewajibkan `reason` (422 bila kosong).
- Approval queue: `GET /admin/approvals`, `POST /admin/approvals/{id}` (`admin_handler.go:79-81`),
  scope supervisor = tim sendiri (`admin_service.go:537`).
- Admin "Tim Saya" (`admin/app/tim/page.tsx`, #34): membaca `GET /admin/team/attendance`; menu tampil
  bila pengguna punya izin `approval.view`; tab dan tanggal disimpan di URL.

### Aturan bisnis (observed)
1. Satu check-in & satu check-out per hari: `ErrAlreadyCheckedIn` / `ErrAlreadyCheckedOut`
   (`attendance_service.go:15-19`).
2. Di luar radius **tidak ditolak**: foto jadi wajib dan record masuk `approval_status='pending'`
   (`attendance_service.go:74-77`, `ErrPhotoRequired:23`, `approvalFor():184`).
3. Auto-approve hanya bila: di dalam radius **dan** lokasi bukan `field` **dan** foto ada (`:185`).
4. Tanpa shift yang berlaku, telat = check-in sesudah `work_start` + `late_grace_minutes`
   (default 10) pada hari di `workdays`; di luar `workdays` tidak pernah telat. Bila `work_start`
   kosong, dipakai `cutoffHour:00` lokal (`statusFor`). Absen QR belum memakai aturan ini.
   `early_leave` (turunan, dihitung saat dibaca): dengan shift berlaku mengikuti jam shift; tanpa
   shift, check-out sebelum `work_end` pada hari di `workdays`, kecuali setting
   `attendance_window_mode=off` (default `mark`). Mode `block` (#25): check-in TANPA shift
   berlaku ditolak (422, `ErrOutsideAttendanceWindow`) di luar `work_start - late_grace_minutes`
   s/d `work_end` pada hari di `workdays`; check-out tidak pernah ditolak; pegawai berjadwal
   shift belum tercakup aturan ini. `attendance_window_mode` (`off`|`mark`|`block`) dan
   `late_grace_minutes` (0–1439) diubah lewat `PUT /admin/settings` atau `/pengaturan`.
5. Device & IP **dicatat**, bukan ditegakkan (`AttendanceInput.Device/IPAddress:38-39`,
   `migrations/004_device_ip.sql`).
6. `source` = `app` | `qr` | `manual` (`domain/models.go`), QR publik punya rate limit
   per IP 10/menit (`qr_service.go:21-37`).

### Tes yang ada (observed)
`attendance_service_test.go`: `TestCheckInAndCheckOutFlow`, `TestCheckOutWithoutCheckInFails`,
`TestLateStatus`, `TestTodayState`, `TestGeofence` — **tidak ada** tes untuk policy foto,
approval pending, device/IP, QR publik, atau cutoff vs setting.

### Gap (inferred, belum requirement)
| Gap | Dampak | Usulan change |
|---|---|---|
| Jam kerja tidak mengikat (cutoffHour hardcoded) | HR ubah setting tanpa efek | EPIC #23 tiket A1–A3 |
| Belum ada koreksi "lupa absen" | sengketa kehadiran | EPIC #23 tiket B1–B6 |
| Device/IP hanya dicatat | sulit menolak perangkat tak dikenal | `device-binding` (P2) |
| Tidak ada offline buffer | absen gagal di sinyal buruk | `offline-attendance` (P1) |
| Tidak ada anti-mock/liveness | foto/GPS bisa dipalsukan | `attendance-security` (P2) |
| Belum ada penjadwalan shift | tidak cocok untuk operasi 24/7 | `shift-scheduling` (P0 lanjutan) |
| Tidak ada audit perubahan absensi | override hanya menyimpan hasil | `identity-audit` (P0) |

### Unknown
Ambang radius per lokasi vs global (dibaca dari `locations`), perilaku zona waktu klien,
dan apakah `PATCH /admin/attendance` boleh mengubah tanggal (belum diverifikasi runtime).
