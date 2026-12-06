# Design: RBAC + Approval Bertingkat — Absen Kilat

> Issue #17. Status: **sebagian terimplementasi** — lihat §10 (rekonsiliasi dengan `main` @ `556debc`, 2026-12-06). §1–§9 adalah desain asal (2025-08) dan dipertahankan sebagai riwayat; bila bertentangan dengan §10, kode dan §10 yang berlaku.
> Benchmark: Mekari Talenta, SAP SuccessFactors, Zoho People, OrangeHRM (open source), Jibble.

## 1. Prinsip

1. **Role berbasis hierarki** — akses menurun ke bawah, tidak ada "semua bisa semua".
2. **Pembatasan menu & aksi per role** — frontend (sidebar) dan backend (middleware) enforce bersama; backend adalah sumber kebenaran.
3. **Approval bertingkat** — rekaman absen punya status hidup: `pending → approved / rejected`, dengan jejak audit.
4. **Data scoping** — supervisor hanya melihat timnya; HR/admin melihat semua; karyawan hanya dirinya.
5. **Konfigurabel** — alur approval bisa disederhanakan (1 tingkat) atau diperdalam (2 tingkat) sesuai kebijakan perusahaan.

## 2. Benchmark ringkas (pola umum sistem mature)

| Sistem | Role | Approval | Catatan |
|---|---|---|---|
| Mekari Talenta | Admin, HR, Manager, Employee | Cuti/absensi: employee → manager approve | Geofence + foto |
| SAP SuccessFactors | System Admin, HR, Manager, Employee | Approval workflow + escalation, delegated admin | Enterprise-grade |
| Zoho People | Admin, Manager, Employee (custom roles) | Multi-level approval, role-based menu | QR attendance ada |
| OrangeHRM | Admin, ESS, Supervisor | Attendance dapat di-edit admin; approval utk leave | Open source |
| Jibble | Owner, Admin, Manager, Member | Geo + **QR check-in**, foto opsional/wajib | Paling mirip kebutuhan kita |

**Pola yang diadopsi:** hierarki role + permission matrix + approval workflow + audit trail + konfigurasi wajib-foto.

## 3. Model Role (usulan)

| Role | Deskripsi | Menu utama |
|---|---|---|
| `super_admin` | Pemilik sistem, akses penuh + pengaturan | Semua + Pengaturan + Akun Admin |
| `hr` | Kelola karyawan & data absensi | Dashboard, Pengguna, Absensi, Laporan, Lokasi, Device |
| `supervisor` | Tim kecil, validasi absensi | Dashboard, **Approval Absen**, Absensi (tim), Laporan (tim) |
| `employee` | Absen & lihat milik sendiri | Mobile: absen, riwayat, profil |

**Relasi:** `users.manager_id → users.id` (supervisor = manager dari sekelompok employee).

## 4. Permission Matrix (menu × role)

| Menu/Aksi | super_admin | hr | supervisor | employee |
|---|---|---|---|---|
| Dashboard | ✅ | ✅ | ✅ (tim) | — |
| Pengguna (CRUD) | ✅ | ✅ | ❌ | ❌ |
| Absensi (semua) | ✅ | ✅ | ✅ (tim) | ❌ |
| Approval Absen | ✅ | ✅ | ✅ (tim) | ❌ |
| Laporan | ✅ | ✅ | ✅ (tim) | ❌ |
| Lokasi / Device | ✅ | ✅ | ❌ | ❌ |
| Pengaturan Sistem | ✅ | ❌ | ❌ | ❌ |
| Ubah status absen (override) | ✅ | ✅ | ⚠️ (tim, dgn catatan) | ❌ |

Enforcement: middleware `RequireRole("super_admin","hr")` di backend; sidebar admin memfilter menu sesuai role; scoping query `WHERE manager_id = ?` untuk supervisor.

## 5. Alur Approval Absen

```
[Karyawan absen (app/QR)] ──► record status = pending (source: app/qr/manual)
        │
        ▼
[Supervisor lihat daftar pending tim] ──► approve / reject (+ alasan)
        │
        ▼
[Opsional: HR konfirmasi] ──► final: approved / rejected
```

- **Auto-approve (KEPUTUSAN 2026-08-15):** absen dari app dalam radius & foto ada → langsung `approved`. Di luar radius / QR / manual / tanpa foto (jika wajib) → `pending`.
- **Escalation:** pending > 24 jam → notifikasi ke HR.
- **Audit trail:** tabel `approval_log` (attendance_id, actor_id, action, reason, created_at).
- **Overrides** (issue #10) selalu tercatat + butuh alasan.

## 6. Perubahan Data Model

```sql
-- migration 006
ALTER TABLE users ADD COLUMN manager_id TEXT REFERENCES users(id);
ALTER TABLE users ADD COLUMN employee_code TEXT UNIQUE;   -- utk QR/identitas

ALTER TABLE attendances ADD COLUMN source TEXT NOT NULL DEFAULT 'app'  -- app|qr|manual
ALTER TABLE attendances ADD COLUMN approval_status TEXT NOT NULL DEFAULT 'pending' -- pending|approved|rejected
ALTER TABLE attendances ADD COLUMN approved_by TEXT;
ALTER TABLE attendances ADD COLUMN approved_at TEXT;
ALTER TABLE attendances ADD COLUMN rejection_reason TEXT;

CREATE TABLE approval_log (
  id TEXT PRIMARY KEY, attendance_id TEXT NOT NULL REFERENCES attendances(id),
  actor_id TEXT NOT NULL REFERENCES users(id),
  action TEXT NOT NULL, reason TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
```

> Catatan: `status` (on_time/late) tetap dipisah dari `approval_status`. Status waktu vs status persetujuan adalah dua hal berbeda.

## 7. Backend Endpoints Baru

- `GET /api/v1/admin/team` — daftar tim (untuk supervisor).
- `GET /api/v1/admin/approvals?status=pending` — daftar butuh persetujuan (scoped).
- `POST /api/v1/admin/approvals/{id}` — body `{action: approve|reject, reason?}`.
- `PATCH /api/v1/admin/attendance/{id}` (issue #10) — override, butuh reason, log otomatis.
- Frontend admin: halaman **Approval** baru + filter menu per role.

## 8. Catatan Implementasi

- Backend: ganti `RequireAdmin` → `RequireRole(roles...)`; `RequireAuth` tetap.
- Frontend admin: `lib/auth.ts` (role dari `/me`) → filter sidebar + guard route.
- Mobile: tidak berubah signifikan (karyawan), hanya status pending muncul di riwayat.
- Migrasi data: user existing → role `employee`, supervisor ditunjuk manual oleh HR.

## 9. Open Question (perlu keputusan user)

1. ~~Auto-approve untuk absen normal (dalam radius + foto)?~~ → **DIPUTUSKAN: ya, auto-approve** (2026-08-15).
2. Butuh role `owner` terpisah dari `super_admin`? (saran: cukup super_admin)
3. Approval 2 tingkat (supervisor → HR) default atau opsional?
4. Employee code: wajib utk semua karyawan? (saran: ya, utk QR & identifikasi cepat)

---

## 10. Rekonsiliasi dengan `main` (556debc, 2026-12-06)

Metode: membaca kode, migrasi, dan registry di `backend/`. Tidak menjalankan aplikasi, test, atau
database. Bukti berupa path berkas; "belum diverifikasi" berarti hanya dibaca, bukan diuji.

### 10.1 Kondisi aktual per butir desain

| Butir desain | Status | Bukti |
|---|---|---|
| 4 role `super_admin/hr/supervisor/employee` | SELESAI | `internal/domain/models.go` (`UserRole`) |
| `users.manager_id`, `employee_code` | SELESAI (beda detail: `employee_code` TEXT default `''` + partial unique index, bukan `UNIQUE` murni, jadi tidak wajib) | `internal/db/migrations/006_rbac_locations.sql` |
| `attendances.source/approval_status/approved_by/approved_at/rejection_reason` | SELESAI | migrasi 006; `internal/repo/attendance_repo.go` |
| Tabel `approval_log` + pencatatan approve/reject/override | SELESAI | migrasi 006; `AdminService.DecideApproval`, override di `admin_service.go` |
| Auto-approve (dalam radius + foto + lokasi bukan `field`) | SELESAI | `approvalFor` di `internal/service/attendance_service.go`; keputusan 2026-08-15 |
| `GET /admin/approvals`, `POST /admin/approvals/{id}`, `GET /admin/team` | SELESAI | `internal/authz/routes.go` (menu `approval`) |
| Scope tim supervisor untuk antrean approval absen | SELESAI | `DecideApproval` menolak jika `owner.ManagerID != actorID`; `Approvals` memfilter `ManagerID` |
| Scope tim untuk Absensi & Laporan supervisor | SELESAI | `internal/service/report_scope.go`; `docs/DESIGN-ACCESS-CONTROL.md` |
| `RequireRole` (backend) | SELESAI, lalu **digantikan** untuk route `/admin/*` oleh `Authorize` berbasis permission; `RequireRole` masih dipakai di roster | `internal/transport/middleware_permission.go`, `roster_handler.go` |
| Filter sidebar per role | SELESAI, dalam bentuk nav dinamis dari `GET /me/permissions` (EPIC #43) | `docs/DESIGN-ACCESS-CONTROL.md` |
| Alasan wajib saat reject | SELESAI | `DecideApproval` |
| Override absen wajib alasan + log | SELESAI (issue #10) | `admin_service.go` (~baris 906) |
| Konfigurasi wajib-foto | SELESAI | setting `photo_policy`, migrasi 006 |
| **Eskalasi pending > 24 jam ke HR** | **BELUM** | tidak ada kode eskalasi di `backend/`; hanya notifikasi umum/reminder |
| **Approval 2 tingkat (supervisor → HR "konfirmasi")** | **BELUM** | `approval_status` hanya `pending/approved/rejected`; tidak ada status/tahap perantara |
| Role `owner` terpisah | BELUM, dan tidak ada keputusan | pertanyaan terbuka #2 |

### 10.2 Hal di kode yang tidak ada di desain asal

- Approval juga ada untuk **cuti**, **lembur**, dan **checkpoint (lupa absen)**, masing-masing alur satu tingkat.
  Checkpoint memakai izin menu `approval` dan punya aturan sendiri (pemohon tidak boleh menyetujui
  miliknya sendiri; bila pemohon punya manajer, hanya manajer itu yang boleh): `internal/service/checkpoint_approval.go:59`.
- HR dan super_admin boleh memutus approval absen apa pun (tanpa scope tim); supervisor hanya timnya.
- Template izin default: supervisor mendapat `approval`, `cuti`, `lembur` view+approve
  (`DefaultRoleTemplates` di `internal/repo/access_repo.go`).

### 10.3 Gap dan butir usang

1. **Cuti dan lembur belum ber-scope tim (perlu verifikasi dengan test).** Dari pembacaan kode,
   `LeaveService.Approve/Reject` dan `OvertimeService` hanya menerima `actorID`, tanpa cek `manager_id`; route
   `/admin/leave/*` dan `/admin/overtime/*` hanya memakai izin menu. Karena template supervisor memberi
   `cuti`/`lembur` approve, supervisor tampak dapat menyetujui cuti/lembur karyawan di luar timnya. Ini
   tidak sejalan dengan prinsip desain #4 (data scoping). Belum dibuktikan dengan test; perbaikannya
   menyentuh RBAC dan masuk kategori security-sensitive, jadi butuh persetujuan owner.
2. **Eskalasi 24 jam** tidak ada. Konsekuensi: absen pending yang tidak ditangani supervisor (atau supervisor
   tanpa penerus) tetap menggantung tanpa peringatan.
3. **Approval 2 tingkat** tidak ada, dan skemanya belum menyiapkan tahap kedua.
4. **Supervisor tidak ada / `manager_id` kosong:** perilaku antrean tidak terdokumentasi di desain (checkpoint
   punya aturan sendiri; absen biasa: HR/super_admin yang memutus). Perlu dinyatakan eksplisit.
5. **Bagian usang di §3, §4, §7, §8:** matriks menu hard-coded dan `RequireRole("super_admin","hr")` sudah
   digantikan model permission (registry + template + override). Gunakan `docs/DESIGN-ACCESS-CONTROL.md`
   untuk akses menu. Nama menu di §3 ("Approval Absen", "Laporan (tim)") kini adalah kunci `approval`, `absensi`, `laporan`.
6. **Delegasi saat supervisor cuti/absen:** tidak ada di kode maupun desain.

### 10.4 Opsi untuk sisa pekerjaan

**A. Scope tim cuti/lembur (gap 1)**
- A1 (rekomendasi): terapkan filter `manager_id` di service cuti/lembur untuk supervisor, meniru
  `DecideApproval`. Perilaku HR/super_admin tidak berubah. Risiko: kecil; perlu test negatif lintas tim.
- A2: cabut `cuti`/`lembur` approve dari template supervisor. Risiko: mengubah perilaku yang mungkin sudah
  diandalkan; hanya berlaku untuk instalasi baru kecuali dimigrasi.
- A3: biarkan, bila owner memang ingin supervisor menyetujui lintas tim. Perlu keputusan tertulis.

**B. Eskalasi pending (gap 2)**
- B1 (rekomendasi): tampilan saja: filter "pending > N jam" di halaman Approval dan notifikasi in-app ke
  HR lewat mekanisme notifikasi yang ada. Tanpa perubahan skema.
- B2: job terjadwal yang mengubah penerima. Lebih besar dan butuh scheduler; tunda sampai ada kebutuhan.
- B3: tidak ada eskalasi.

**C. Approval 2 tingkat (gap 3)**
- C1 (rekomendasi): **tunda**. Tanpa kebutuhan nyata, tambahan status dan tabel tahap menambah kompleksitas
  pada alur yang sudah auto-approve untuk kasus normal.
- C2: bila diperlukan, tahap kedua sebagai tabel `approval_step` terpisah agar `approval_status` dan
  kontrak API tetap kompatibel. Perubahan skema dan API wajib disetujui owner.

### 10.5 Pertanyaan keputusan owner

Aturan bisnis di bawah belum diputuskan; tidak ada yang diasumsikan.

1. Apakah supervisor boleh menyetujui **cuti dan lembur** karyawan di luar timnya? (A1/A2/A3)
2. Pending absen yang tidak ditangani: perlu eskalasi? Bila ya, berapa jam, ke siapa, dan cukup tampilan/notifikasi (B1) atau perlu job otomatis (B2)?
3. Approval 2 tingkat (supervisor → HR): dibutuhkan sekarang, opsional per perusahaan, atau tidak? (C1/C2)
4. Karyawan tanpa `manager_id`: siapa yang berwenang menyetujui absen pending-nya? (saat ini HR/super_admin)
5. Role `owner` terpisah dari `super_admin`? (pertanyaan terbuka #2 desain asal; saran asal: tidak)
6. `employee_code` wajib untuk semua karyawan? (saat ini opsional; pertanyaan terbuka #4)
7. Apakah perlu delegasi approval saat supervisor tidak tersedia?

### 10.6 Pekerjaan sisa (urutan usulan, semuanya menunggu jawaban §10.5)

1. Test negatif scope tim cuti/lembur untuk membuktikan atau menggugurkan gap 1 (aman: hanya test).
2. Perbaikan scope bila terbukti, sesuai keputusan Q1 (security-sensitive: butuh approval owner).
3. Eskalasi sesuai Q2.
4. Approval 2 tingkat hanya bila Q3 menjawab perlu.
5. Menghapus atau menandai ulang §3, §4, §7, §8 setelah keputusan, agar dokumen ini tidak menyesatkan.

Role kustom dan scope data yang bisa diatur ada di luar issue ini (backlog #53, ditunda sampai POC).
