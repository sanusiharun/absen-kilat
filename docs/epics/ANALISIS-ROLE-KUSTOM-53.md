# Analisis singkat — Role kustom + scope data (#53, M10)

Status: **ditunda** sampai POC menunjukkan kebutuhan nyata. Dokumen ini analisis; tidak ada implementasi.
Basis: `origin/main` @ `556debc`; `docs/DESIGN-ACCESS-CONTROL.md`.

## Kebutuhan (menurut issue #53)
- Tabel `roles` + `user_roles` agar owner membuat role sendiri (mis. "HR Recruiter", "Admin Proyek").
- Scope data yang bisa diatur (mis. supervisor lintas proyek), bergantung modul shift.
- Audit perubahan akses tampil di menu Maintenance (satu sistem log).

## Kondisi sekarang
- Role = 4 nilai tetap (`super_admin`, `hr`, `supervisor`, `employee`); template di `role_permissions`.
- Pengecualian per user lewat `user_permission_overrides` (allow/deny), sudah dipakai.
- Scope data diturunkan dari role (`supervisor` = bawahan langsung via `users.manager_id`); tidak bisa diatur per user.
- Tidak ada UI baca `permission_audit`.

## Dampak ke RBAC
- Kolom role di `users` (batasan nilai role: perlu dicek di migrasi 006 dan sesudahnya; migrasi 003 hanya menunjukkan versi awal) dan pengecekan `RequireRole` di route grup admin mengasumsikan 4 role tetap; role kustom menyentuh keduanya.
- Resolver (`authz/resolver.go`) bisa tetap: template per role → union beberapa role. Perlu aturan gabung bila satu user punya >1 role (deny menang tetap).
- Guardrail owner-terkunci dan guard pemberian role (PR #70) harus dihitung ulang untuk role kustom.
- Scope `team|self|all` per user/role memerlukan perubahan query service (laporan, absensi, shift) — bukan hanya data konfigurasi.
- Semua ini security-sensitive → butuh approval owner (AUTONOMY_POLICY §2.3, §9).

## Risiko
- Penumpukan role (role explosion) dan template yang menyimpang tanpa pemilik.
- Eskalasi hak: pembuat role bisa memberi izin lebih besar dari miliknya, kecuali ada aturan "tidak boleh memberi di atas hak sendiri".
- Regresi pada route yang masih mengecek nama role, bukan permission.
- Migrasi data user lama ke `user_roles` harus behaviour-preserving.

## Pemicu kapan layak dikerjakan (usulan, butuh persetujuan owner)
- ≥3 user butuh kombinasi menu yang sama dan override per user sudah menumpuk (aturan praktis di dokumen desain).
- Ada kebutuhan nyata yang tidak bisa dipenuhi 4 role (mis. supervisor lintas proyek) dari pelanggan/POC.
- Modul shift stabil dan model tim/proyek sudah diputuskan.

## Alternatif murah sebelum role kustom
- Tambah template role bawaan baru (mis. `hr_recruiter`) lewat registry + migrasi grant — tanpa tabel `roles`.
- Pakai override per user dengan audit yang bisa dibaca.

## Pertanyaan owner
1. Angka pemicu "≥3 user" dipakai sebagai ambang resmi?
2. Siapa yang boleh membuat/ubah role kustom: hanya `super_admin`?
3. Apakah satu user boleh punya lebih dari satu role?
4. Scope lintas proyek: berdasarkan proyek (`proyek`/`assignments`) atau daftar user manual? (aturan bisnis belum diputuskan)
