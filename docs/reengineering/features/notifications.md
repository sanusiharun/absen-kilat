# notifications
Status: DISCOVERY / unapproved. Baseline c85edc9a96c637037f16e838592a6016902670c9.
## Source inventory
- backend/internal/service/notification_service.go
- backend/internal/transport/notification_handler.go
- backend/internal/repo/notification_repo.go
## Required discovery
Document actors, permissions, trigger, normal and alternative flows, validation, persistence, API request/response/error contracts, privacy, UI and test evidence. Verify actual behavior against source and tests; distinguish observed from desired. Business rules and acceptance scenarios remain TBD until reviewed. No implementation authorization.

## Pengingat absen: rujukan tunggal (#41, #12)
Observed dari kode di main `102f2a6`; belum diuji di perangkat.
- E1 (#39): preferensi per user lewat `GET`/`PATCH /api/v1/me/reminder`; default nonaktif, jam `08:45`, zona `Asia/Jakarta`.
- E2 (#40, PR #111): local notification di `mobile/src/lib/reminders.ts`, toggle di tab Profil.

Batasan local notification:
- Yang dijadwalkan hanya satu notifikasi untuk hari berjalan. Jadwal dibangun ulang saat tab Beranda difokuskan atau toggle dinyalakan; bila aplikasi tidak dibuka pada hari itu, tidak ada pengingat.
- Tidak dijadwalkan bila izin notifikasi tidak diberikan, hari itu bukan `workdays`, jam pengingat sudah lewat, atau sudah check-in saat jadwal dibangun.
- Bukan push dari server (E3, ditunda).

Hubungan dengan #12: #12 juga menyebut notifikasi terarah dengan trigger admin atau terjadwal. E1/E2 tidak mencakup trigger admin. Trigger admin diusulkan di PR #131 (belum di-merge). Apakah #12 ditutup sebagai digantikan E1/E2 masih menunggu keputusan owner.
