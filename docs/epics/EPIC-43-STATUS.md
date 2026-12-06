# Status EPIC #43 — Akses Menu per User (rilis 0.6)

Rekonsiliasi terhadap `origin/main` @ `556debc` (2026-12-06). Hanya dokumen; tidak ada perubahan kode.
Rencana asal: `docs/plans/2026-11-26-akses-menu-per-user.md`. Desain aktual: `docs/DESIGN-ACCESS-CONTROL.md`.

## Checklist tiket

| Tiket | Butir | Status | Bukti |
|---|---|---|---|
| #44 M1 | Registry menu & permission | SELESAI | `backend/internal/authz/registry.go`; `authz_test.go`; commit `1011d00` (PR #55) |
| #45 M2 | Migrasi tabel + seed template | SELESAI | `backend/internal/db/migrations/011_access_control.sql`, `012`, `013`; `DefaultRoleTemplates` di `repo/access_repo.go` |
| #46 M3 | Resolver + middleware | SELESAI | `authz/resolver.go` (deny menang), `transport/middleware_permission.go` (default-deny route `/admin/*` tak terpetakan); `middleware_permission_test.go` |
| #47 M4 | `GET /me/permissions` + nav dinamis | SELESAI | `transport/access_handler.go`; `admin/components/admin-shell.tsx` |
| #48 M5 | Checkbox per menu di edit user | SELESAI | `admin/components/menu-access.tsx`, `admin/app/pengguna/page.tsx`; commit `3100645` |
| #49 M6 | Matriks aksi per menu | SELESAI | `authz/routes.go` (method HTTP → aksi); registry deklarasi aksi |
| #50 M7 | Akses efektif + asal izin | SELESAI (lihat catatan 1) | `service/access_service.go`, `access_service_test.go` |
| #51 M8 | Guardrail owner tidak terkunci | SELESAI | `service/access_service.go`; `rbac_service_test.go` |
| #52 M9 | Dokumen peta menu→permission→route | SELESAI (lihat catatan 2) | `docs/DESIGN-ACCESS-CONTROL.md` |
| #53 M10 | Role kustom + scope data | DITUNDA (P2, sengaja) | analisis: `docs/epics/ANALISIS-ROLE-KUSTOM-53.md` |

Semua tiket #44–#52 berstatus closed di GitHub. Verifikasi saya: `go test ./internal/authz/ ./internal/transport/ ./internal/service/` PASS di `556debc`.
Klaim "verifikasi live di VPS" pada komentar tiket lama berasal dari komentar, bukan saya periksa ulang (tidak ada akses produksi): TIDAK DIKETAHUI oleh worker ini.

## Pekerjaan setelah epic yang memperluas model
- PR #70 (identity-hardening slice 1): guard pemberian role, pemisahan permission `menu.akses.*` (migrasi 012/013).
- EPIC #60 shift: permission `menu.shift.*`, `menu.roster.*` (migrasi 019, 020; PR #89, #97).
- PR #93: penegakan `ScopeTeam` pada laporan & ekspor (`service/report_scope.go`).

## Catatan / gap
1. **Akses efektif user lain**: #50 meminta halaman "kenapa user boleh". Bukti di main: `GET/PATCH /admin/users/{id}/permissions` + badge "override allow|deny / dari role" di UI (commit `3100645`). Apakah penjelasan asal tiap izin lengkap (role vs allow vs deny) di UI: dari pesan commit ya; tidak saya uji di browser → TIDAK DIKETAHUI.
2. **Angka seed usang**: DESIGN-ACCESS-CONTROL.md menyebut seed `super_admin 26 · hr 24 · supervisor 9 · employee 2`. Sejak itu ditambah permission akses/shift/roster/checkpoint, jadi angka kemungkinan sudah berbeda. Perlu dicek ulang dari `DefaultRoleTemplates()` lalu diperbarui (dokumen kecil, risiko rendah).
3. **Seed hanya sekali**: permission baru tidak otomatis masuk role yang sudah ada (butuh migrasi grant, seperti 013/019/020). Risiko berulang tiap menu baru; pola migrasi grant sudah ada, tapi belum ada tes yang menjamin menu baru punya grant.
4. **Audit perubahan akses**: `permission_audit` tertulis (`repo/access_repo.go`), tapi tidak ada endpoint/halaman baca. #53 meminta tampil di menu Maintenance; menu Maintenance TIDAK ADA di `admin/app`.
5. **Scope data per user** (`all|team|self`) masih turunan role (lihat dokumen desain "Batasan saat ini").
6. Konfigurasi/tes P0 "nav tiap role identik dengan hari ini": tidak ada tes otomatis yang membandingkan dengan snapshot lama → TIDAK DIKETAHUI.

## Pekerjaan sisa
- [ ] Segarkan angka seed & daftar menu di `DESIGN-ACCESS-CONTROL.md` (docs saja).
- [ ] Tes yang gagal bila menu di registry tidak punya route/grant template (tutup risiko catatan 3) — butuh perubahan kode; di luar PR ini.
- [ ] Endpoint + UI baca `permission_audit` (catatan 4) — butuh keputusan owner (lihat pertanyaan).
- [ ] #53 role kustom: tunggu pemicu.

## Pertanyaan keputusan owner
1. Apakah epic #43 boleh ditutup setelah #53 dipindah ke epic/backlog terpisah, atau tetap terbuka sampai P2?
2. Apakah riwayat perubahan akses (`permission_audit`) perlu bisa dilihat di UI sekarang? Jika ya: menu baru atau bagian di Pengguna, dan siapa yang boleh melihat?
3. Apakah tes guard "menu baru wajib punya route + grant" boleh dikerjakan sebagai tiket kecil?
