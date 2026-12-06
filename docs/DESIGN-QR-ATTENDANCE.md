# Design: Absensi via Scan QR Code Lokasi Kantor

> Issue #18. Status: **desain + rekonsiliasi dengan `main` @ `556debc`** (2026-12-06). Jalur QR sudah diimplementasikan; bagian 8 di bawah memuat kondisi aktual, gap, opsi, dan keputusan owner. Bagian 1–7 adalah desain awal (konteks historis).
> Benchmark: Jibble (QR check-in), Zoho People (QR attendance).

## 1. Tujuan

Memberi jalur absen **tanpa aplikasi mobile & tanpa login** untuk tamu/karyawan di lokasi: scan QR di kantor → isi form web singkat → absen tercatat → **divalidasi supervisor** (karena tidak ada bukti GPS/foto dari app).

## 2. Alur (end-to-end)

```
[Admin] buat QR utk lokasi tertentu (POST /admin/qr) 
   → QR berisi URL publik + token: https://absen.example.com/qr?t=<token>
        │
        ▼ (dicetak / ditampilkan di kantor)
[Karyawan/tamu] scan QR (kamera HP) → buka halaman web publik
   → form: Email ATAU Kode Karyawan + Nama + (opsional) selfie
        │
        ▼ POST /public/attendance/qr
[Backend] validasi token QR → cari user by email/employee_code
   → DEDUP: sudah ada absen (user + tanggal + tipe) → TOLAK (gagalkan proses terakhir)
   → simpan attendance: source='qr', approval_status='pending', lokasi = lokasi QR
        │
        ▼
[Supervisor] di admin: daftar pending → approve/reject (+ alasan)
   → final: approved / rejected
```

## 3. Detail Keputusan Desain

### 3.1 QR Code
- Isi QR: **URL + token** (`https://<host>/qr?t=<token>`), bukan data sensitif.
- Token: `uuid` acak, tersimpan di tabel `qr_tokens` (id, location_id, token, active, expires_at, created_by).
- Token **terikat lokasi** → absen tercatat di lokasi tersebut (bukan lokasi GPS).
- Opsional: token bisa expire (mis. harian) atau permanen per lokasi.

### 3.2 Identitas tanpa login
- Input: **Email** atau **Kode Karyawan** + Nama (untuk verifikasi cepat).
- Backend mencocokkan `users.email` (NOCASE) atau `users.employee_code`.
- Jika tidak ditemukan → tampilkan "Kode/email tidak dikenal, hubungi HR" (tidak bocorkan data).
- **Rate limit** per IP (mis. 5 req/menit) + minimal anti-spam; CAPTCHA opsional bila diserang.

### 3.3 Aturan Duplikasi (dedup)
- Kunci duplikasi: `(user_id, tanggal_lokal, type)` — seperti aturan check-in ganda yang sudah ada.
- **Jika duplikat → proses terakhir DITOLAK** ("Anda sudah absen hari ini") — persis permintaan: "jika ada data duplikasi saat absen akan gagalkan proses terakhir".
- Tambahan: 1 QR hanya boleh dipakai 1x per user per hari per type (dicek sama).

### 3.4 Status & Validasi
- Semua absen QR masuk `approval_status='pending'` (tidak ada bukti GPS).
- Supervisor melihat pending di halaman **Approval** (scoped ke tim).
- Approve/reject + alasan → `approval_log`.
- **Alur sama dengan RBAC design** (docs/DESIGN-RBAC.md) — QR adalah salah satu "source" yang selalu pending.

### 3.5 Keamanan
- Endpoint publik `POST /public/attendance/qr` **tanpa auth** tapi: token valid + rate limit + body kecil + tanpa data sensitif di respons.
- QR token tidak bisa ditebak (uuid v7), bisa di-revoke admin.
- Tidak ada endpoint publik lain; semua tetap di balik auth.

## 4. Perubahan Data Model (gabung dengan RBAC migration 006)

```sql
ALTER TABLE attendances ADD COLUMN source TEXT NOT NULL DEFAULT 'app';      -- app|qr|manual
ALTER TABLE attendances ADD COLUMN approval_status TEXT NOT NULL DEFAULT 'pending';

CREATE TABLE qr_tokens (
  id TEXT PRIMARY KEY,
  location_id TEXT NOT NULL REFERENCES locations(id),
  token TEXT NOT NULL UNIQUE,
  active INTEGER NOT NULL DEFAULT 1,
  expires_at TEXT,
  created_by TEXT NOT NULL REFERENCES users(id),
  created_at TEXT NOT NULL
);
```
(butuh tabel `locations` dari issue #9 — multi-lokasi.)

## 5. Backend & Frontend

**Backend:**
- `POST /admin/qr` (admin buat token utk lokasi) → `{token, url}`.
- `GET /admin/qr` / `DELETE /admin/qr/{id}` (list & revoke).
- `POST /public/attendance/qr` — publik: body `{token, email|employee_code, name?}` → validasi → dedup → create pending.
- Attendance handler: sertakan `source` + `approval_status` di respons.

**Frontend:**
- Admin: halaman **QR** (dalam menu Lokasi atau Device) — generate, tampilkan QR (bisa gambar SVG/PNG via library kecil `qrcode`), revoke.
- Halaman web publik (route `/qr` di admin app atau app kecil terpisah): form minimal + halaman sukses/gagal. **Tanpa login, mobile-friendly.**
- Admin: halaman **Approval** (issue #17) menampilkan pending dari source qr/manual/luar-radius.

## 6. Batasan & Catatan

- Absen QR TIDAK punya bukti GPS → bergantung pada validasi supervisor; itu disengaja (jalur cadangan).
- Selfie opsional di form QR → kalau ada, bukti tambahan utk supervisor.
- Integrasi notifikasi: saat pending dibuat, supervisor dapat notif (pakai fitur notifikasi yang sudah ada).
- Kapasitas: 200 karyawan × 2/hari = 400 request/hari — rate limit per IP tidak jadi masalah.

## 7. Open Question (perlu keputusan user)

1. QR token permanen per lokasi, atau di-generate ulang berkala (mis. harian/mingguan)?
2. Tamu/non-karyawan boleh pakai QR? (kalau ya, perlu tipe record 'guest' — di luar scope awal, saran: karyawan dulu)
3. Selfie di form QR: wajib atau opsional?
4. Halaman publik: pakai subdomain terpisah atau route di app admin yang sama?

---

## 8. Rekonsiliasi dengan `main` @ `556debc` (2026-12-06)

Hanya dokumen; tidak ada perubahan kode. Bukti = path file / PR di `main`. "Tidak diketahui" = tidak ada bukti di repo.

### 8.1 Kondisi aktual vs desain awal

| Butir desain | Status | Bukti |
|---|---|---|
| `POST/GET/DELETE /admin/qr` | SELESAI | `backend/internal/transport/qr_handler.go`; izin `lokasi` view/create/delete di `backend/internal/authz/routes.go:36-38` |
| `POST /public/attendance/qr` tanpa auth, multipart | SELESAI | `qr_handler.go` (`RegisterPublicRoutes`), `cmd/api/main.go` (di luar grup auth) |
| Tabel `qr_tokens`, kolom `source`, `approval_status` | SELESAI | `db/migrations/006_rbac_locations.sql`, `007_rbac_qr.sql` |
| Absen QR selalu `pending`, `source='qr'`, lokasi = lokasi token | SELESAI | `service/qr_service.go` `RecordQRAttendance` |
| Dedup (user + hari lokal + check_in) → tolak yang terakhir | SELESAI | `qr_service.go` (pesan "Anda sudah absen hari ini"). Tes khusus dedup: tidak ditemukan |
| Identitas email ATAU kode karyawan; pesan generik bila tak dikenal | SELESAI | `qr_service.go` `findUser` |
| Rate limit per IP | SELESAI, dengan batas | 10 req/menit (desain: 5), in-memory, kunci `RemoteAddr` saja (`transport/attendance_handler.go` `clientIP`) |
| Revoke token | SELESAI | `Revoke`, `ValidForAttendance` menolak token nonaktif |
| Satu QR aktif per lokasi, tampil ulang QR aktif | SELESAI (tambahan di luar desain) | PR #160 (#151), `qr_service_test.go` `TestQrOneActiveTokenPerLocation` |
| `GET /admin/qr` hanya kirim token untuk QR yang masih aktif | SELESAI (tambahan) | commit `2f9f1a0`, `transport/qr_list_token_test.go` |
| Halaman admin QR | SELESAI, di halaman Lokasi (bukan halaman terpisah) | `admin/app/lokasi/page.tsx`; `admin/app/qr/page.tsx` adalah form publik |
| Form publik `/qr?t=` (email/kode, nama, foto opsional) | SELESAI | `admin/app/qr/page.tsx`. Route di app admin yang sama (jawaban de facto untuk pertanyaan 4) |
| Supervisor approve/reject pending, kolom Source | SELESAI | `admin/app/approval/page.tsx`; `POST /admin/approvals/{id}` (`authz/routes.go:88`) |
| Token uuid v7 | BERBEDA | Implementasi: 32 byte acak hex (`qr_service.go` `randomHex`). Kekuatan setara/lebih baik; desain usang |
| Token bisa expire | SEBAGIAN | Pengecekan `expires_at` ada, tetapi `Generate` tidak pernah mengisinya dan tidak ada API/UI untuk mengaturnya, jadi token permanen sampai di-revoke |
| Notifikasi ke supervisor saat pending dibuat | TIDAK DITEMUKAN | Tidak ada pemanggilan notifikasi di `qr_service.go` |
| Selfie wajib/opsional | OPSIONAL (de facto) | Disimpan bila dikirim; `photo_policy` tidak dievaluasi di jalur QR |
| Tamu/non-karyawan | TIDAK ADA | Hanya user terdaftar aktif |
| Audit generate/revoke | TIDAK DITEMUKAN | Tidak ada pencatatan di service/handler QR |

### 8.2 Gap (urut prioritas usulan)

1. **Base URL hardcoded** `http://43.157.243.110:3000/qr?t=` (`qr_service.go:19`): IP + HTTP, bukan konfigurasi. QR yang dicetak menunjuk host/protokol ini; ganti host berarti ganti kode dan cetak ulang. Perubahan konfigurasi/deploy: butuh approval owner.
2. **Token permanen, tanpa rotasi.** Poster lama / foto QR yang bocor tetap valid sampai revoke manual.
3. **Penyalahgunaan identitas.** Siapa pun yang memegang token dan tahu email/kode rekan dapat membuat absen pending atas nama rekan itu. Mitigasi saat ini hanya review supervisor. Bukti bahwa ini terjadi: tidak diketahui.
4. **Rate limit per IP tidak proxy-aware.** Bila backend di belakang reverse proxy, semua klien berbagi satu IP. Apakah produksi memakai proxy: tidak diketahui dari repo.
5. **Status QR selalu `on_time`** (`qr_service.go:171`), tidak memakai `work_start`/grace dari migrasi `024_work_window.sql` (PR #135). Dampak ke laporan keterlambatan: absen QR tidak pernah tercatat telat. Perlu keputusan aturan bisnis.
6. **Lat/lng record = koordinat lokasi QR**, bukan posisi pelapor. Laporan/peta tampak seperti absen dalam radius. Perlu keputusan: NULL + `location_id` saja, atau tetap.
7. **Hanya check-in.** Tidak ada check-out via QR. Perlu keputusan.
8. **Notifikasi supervisor, audit token, tes dedup/rate limit/revoke-expired** belum ada.

### 8.3 Opsi dan rekomendasi

| Gap | Opsi | Rekomendasi |
|---|---|---|
| 1 Base URL | (a) env var, gagal start bila kosong; (b) turunkan dari `Host` request admin | (a). Perubahan konfigurasi, jadi butuh approval owner |
| 2 Token | (a) tetap permanen; (b) expiry per token + regenerate; (c) token berputar harian (QR layar) | (b) bila poster dicetak; (c) hanya bila ada layar di lokasi. Tunggu jawaban Q1 |
| 3 Identitas | (a) status quo + review supervisor; (b) tambah PIN/kode kedua; (c) wajib selfie | (a) sekarang, (c) bila ada bukti penyalahgunaan. (b) menyentuh auth, jadi security-sensitive dan butuh approval |
| 4 IP | (a) status quo; (b) percaya `X-Forwarded-For` hanya dari proxy yang dikenal | (b) setelah owner memastikan topologi produksi |
| 5 Status | (a) tetap `on_time` + wajib review; (b) hitung dari `work_start` | (b), tetapi aturan bisnis telat untuk absen pending belum diputuskan. Tanya owner |
| 6 Lat/lng | (a) tetap; (b) NULL + `location_id` | (b), pemeriksaan dampak ke laporan/ekspor dulu. Ubah data/API, jadi butuh persetujuan owner |
| 8 Tes | tambah tes dedup, rate limit, revoke/expired, unknown user | Kerjakan; low-risk, tanpa perubahan perilaku |

### 8.4 Pertanyaan keputusan owner

1. (Q1 desain) Token permanen per lokasi, atau berotasi? Bila rotasi: harian/mingguan, dan apakah ada layar di lokasi?
2. (Q2) Tamu/non-karyawan boleh memakai QR? Desain awal menyarankan karyawan dulu; implementasi saat ini karyawan saja.
3. (Q3) Selfie wajib atau opsional? Saat ini opsional. Apakah `photo_policy` berlaku untuk QR?
4. (Q4) Halaman publik tetap di app admin yang sama (kondisi sekarang), atau subdomain terpisah?
5. Berapa host/domain HTTPS final untuk URL di QR? Boleh base URL jadi konfigurasi?
6. Bagaimana absen QR dinilai telat/tepat waktu? Apakah check-out via QR diperlukan?
7. Apakah supervisor perlu notifikasi saat ada pending QR?
8. Apakah backend produksi di belakang reverse proxy (menentukan perbaikan rate limit)?
9. Apakah lat/lng record QR boleh dikosongkan agar tidak tampak seperti GPS?

### 8.5 Pekerjaan sisa (tidak dikerjakan di PR ini)

Tes QR tambahan (tanpa approval); sisanya menunggu jawaban 1–9. Dokumen discovery terkait: `docs/reengineering/features/qr-geofence.md`. Bagian "Tes yang ada: tidak ada" di sana sudah usang (ada `qr_service_test.go` dan `qr_list_token_test.go`).
