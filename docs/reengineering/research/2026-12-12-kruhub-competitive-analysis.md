# Riset pembanding: Kruhub vs sistem HR yang sudah matang

Status: **RESEARCH / DRAFT** — bukan requirement yang disetujui. Tidak mengubah kode, API, data, atau RBAC.
Tanggal: 2026-12-12. Baseline kode: `main` `2d53847`.
Konteks: `absen-kilat` direncanakan di-rebrand menjadi **Kruhub** (HR management system). Nama repo dan kode belum berubah.

Label bukti (mengikuti CONSTITUTION §2):

- **[OBS]** observed — dibaca langsung dari kode/dokumen repo ini.
- **[EXT]** sumber publik pihak ketiga; tautan di bagian Sumber. Klaim vendor = klaim pemasaran, belum diuji.
- **[INF]** inferensi penulis; belum diverifikasi.
- **[?]** tidak diketahui / tidak ditemukan di sumber publik.

Dokumen ini **tidak** memuat identitas klien, harga penawaran Kruhub, atau data pribadi (INTEGRATED-BACKLOG §7). Harga vendor lain adalah harga publik mereka.

---

## 1. Ringkasan

1. Kruhub hari ini adalah **sistem absensi + time management** yang cukup lengkap, dengan kekhususan yang tidak umum di HRIS Indonesia: **proyek/kapal, mitra (kru lepas), penugasan, shift 24/7 lintas tengah malam, QR per lokasi, dan checkpoint**. [OBS]
2. HRIS Indonesia yang matang (Mekari Talenta, Gadjian, LinovHR, GreatDay HR) memenangkan pasar lewat **payroll yang patuh regulasi lokal (PPh 21, BPJS, e-Bupot)**, **anti-fraud absensi (face recognition, liveness)**, dan **ESS mobile** yang memuat slip gaji. Kruhub belum punya ketiganya kecuali ESS dasar. [EXT][OBS]
3. Software crew management maritim/offshore (RiteCrew, OceaniQ Crew Manager, RadiantFleet, smartPAL) kuat di **sertifikat & masa berlaku, rotasi kru per kapal/proyek, dan payroll kru**. Mereka berorientasi pasar global (contoh: harga RiteCrew dalam EUR, kepatuhan STCW/MLC). Dukungan PPh 21/BPJS tidak ditemukan di sumber publik mereka. [EXT][INF]
4. **Peluang posisi [INF]:** Kruhub bisa mengisi celah di antara dua kelompok itu — *HRIS lokal untuk tenaga kerja proyek/lapangan/offshore*: kepatuhan Indonesia + penugasan proyek/kapal + sertifikat kru + honorarium mitra.
5. Gap terbesar menuju "HRMS", berurutan menurut nilai bisnis dan dependency (§6): **payroll inti → PPh 21 TER + BPJS → slip gaji di ESS → sertifikat/kompetensi + rotasi → anti-fraud absensi → offline**.

## 2. Metode dan batasan

- Fitur Kruhub dipetakan dari `docs/reengineering/features/*`, `backlog/INTEGRATED-BACKLOG.md`, rute HTTP di `backend/internal/transport` dan `backend/cmd/api/main.go`, migrasi `backend/internal/db/migrations/001–028`, halaman `admin/app/*`, dan layar `mobile/app/*`.
- Keberadaan rute/tabel **tidak** berarti perilaku sudah terverifikasi (features/INDEX.md: status DISCOVERY).
- Pembanding dipilih karena relevan untuk pasar Indonesia (4), sebagai acuan global (2), dan untuk niche maritim/offshore yang sudah dilayani kode Kruhub (4).
- Sumber pembanding adalah halaman publik vendor dan situs review. Tidak ada uji coba produk. Detail tiap paket berbeda per vendor; tanda ✓ berarti fitur ada di **salah satu** paket.

## 3. Profil Kruhub saat ini [OBS]

| Area | Yang sudah ada | Bukti |
|---|---|---|
| Identitas & akses | Login, refresh token, register, verifikasi email, lupa/reset password, rate limit auth; peran `super_admin`, `hr`, `supervisor`, `employee`; izin per menu | migrasi `003`, `011–017`; rute `/login`, `/refresh`, `/verify-email`, `/admin/users/{id}/permissions` |
| Absensi | Check-in/out, foto, geofence radius; di luar radius → pending approval; aturan telat dengan grace | `features/attendance.md`; `attendance_service.go` |
| QR per lokasi | Token QR per lokasi, form publik tanpa login | `features/qr-geofence.md` |
| Checkpoint | Titik checkpoint dan absensi sumber checkpoint | migrasi `025`, `026`; `mobile/app/checkpoint.tsx` |
| Perangkat & IP | Device dan IP dicatat (belum ada aturan penolakan) | migrasi `004`; `admin/app/device` |
| Shift & roster | Shift, penugasan shift, roster, aturan sesi lintas tengah malam | migrasi `018–020`, `024`; `features/shift-crossing-session-rule.md` |
| Cuti | 5 tipe (tahunan 12 hari, sakit, darurat, melahirkan 90 hari, ayah 3/5/7), kuota, lampiran, approval | migrasi `008` |
| Lembur | Pengajuan, approval, menit lembur bulanan (belum dikonversi ke uang) | migrasi `009`; `overtime_service.go:23` |
| Proyek/kapal & mitra | Proyek (kode SPK, nama kapal, klien), mitra (kru lepas), penugasan dengan peran (diver, NDT, rigger) | migrasi `010` |
| Approval | Antrean approval, scope supervisor = tim sendiri, "Tim Saya" | `features/attendance.md` |
| Laporan | Statistik harian, tren, laporan per user, cuti, lembur, ringkasan, endpoint export | rute `/admin/reports/*`, `/admin/trends` |
| Notifikasi | Notifikasi in-app, pengingat absen lokal di mobile (bukan push server) | `features/notifications.md` |
| Lain-lain | Banner, branding sistem, feature flag | migrasi `023`, `027`, `028` |
| Klien | Admin web Next.js 16; ESS mobile Expo SDK 54 (absen, cuti, riwayat, notifikasi, profil, scan) | `admin/package.json`, `mobile/package.json` |
| Data | SQLite (`glebarez/sqlite`) | `backend/go.mod` |

**Belum ada sama sekali [OBS]:** payroll, slip gaji, PPh 21, BPJS, reimbursement, rekrutmen, penilaian kinerja, training/kompetensi, sertifikat & masa berlaku, absensi offline, face recognition/liveness, deteksi fake GPS/root, push notification server, integrasi mesin fingerprint atau bank (INTEGRATED-BACKLOG §1, dan tidak ditemukan di rute/migrasi).

**Kelemahan yang sudah tercatat [OBS]** (`features/qr-geofence.md`): token QR tanpa masa berlaku efektif, base URL QR hardcoded ke IP HTTP, identitas QR hanya dari email/kode karyawan tanpa verifikasi, jalur QR tidak mengevaluasi geofence.

## 4. Pembanding

| Kelompok | Produk | Alasan dipilih |
|---|---|---|
| HRIS Indonesia | Mekari Talenta | Pemimpin pasar; payroll + kepatuhan lokal + anti-fraud |
| | Gadjian | Harga publik, fokus UMKM < 100 karyawan |
| | LinovHR | Modul lengkap, kuat di shift & offline |
| | GreatDay HR | Fokus absensi mobile anti-fraud |
| Global | Rippling | Acuan platform modular HR + IT |
| | BambooHR | Acuan HRIS SMB global |
| Crew management | RiteCrew, OceaniQ Crew Manager, RadiantFleet, smartPAL | Mewakili niche kapal/offshore yang sudah dilayani migrasi `010` |

## 5. Matriks fitur

Legenda: ✓ ada · ◐ sebagian · ✗ tidak ada · ? tidak ditemukan di sumber publik.

| Kapabilitas | Kruhub [OBS] | Talenta | Gadjian | LinovHR | GreatDay | Rippling | BambooHR | Crew mgmt |
|---|---|---|---|---|---|---|---|---|
| Absensi mobile + GPS/geofence | ✓ radius | ✓ | ✓ | ✓ | ✓ | ◐ mobile clock-in | ◐ mobile time clock | ? |
| Foto bukti absen | ✓ | ✓ | ? | ✓ selfie | ✓ | ? | ? | ? |
| Face recognition | ✗ | ✓ | ◐ via Hadirr | ? | ✓ face matching | ? | ? | ? |
| Liveness / anti-spoofing | ✗ | ✓ | ◐ via Hadirr | ? | ✓ | ? | ? | ? |
| Absensi offline + sync | ✗ | ✓ | ? | ✓ | ? | ? | ? | ? |
| QR / kiosk / mesin fingerprint | ◐ QR | ✓ kiosk tablet + fingerprint | ✓ fingerprint | ✓ mesin | ? | ✓ kiosk | ✓ iPad kiosk | ? |
| Shift & roster | ✓ termasuk lintas tengah malam | ✓ multiple shift | ? | ✓ rotasi, tukar shift | ? | ? | ? | ✓ rotasi/hitch |
| Koreksi absensi oleh karyawan | ◐ override admin | ? | ? | ✓ | ✓ | ? | ✓ edit timesheet | ? |
| Cuti | ✓ | ✓ | ✓ | ✓ | ? | ✓ | ✓ | ✓ |
| Lembur | ✓ menit | ✓ | ✓ | ✓ | ? | ✓ | ✓ | ? |
| Payroll | ✗ | ✓ | ✓ | ✓ | ✓ integrasi | ✓ | ✓ add-on | ✓ |
| PPh 21 otomatis | ✗ | ✓ | ✓ | ? | ? | ? | ? | ? |
| e-Bupot / Coretax | ✗ | ✓ | ? | ? | ? | ? | ? | ? |
| BPJS | ✗ | ✓ termasuk SIPP | ✓ | ? | ? | ? | ? | ? |
| Slip gaji di ESS | ✗ | ✓ | ✓ | ✓ | ? | ? | ? | ✓ |
| Reimbursement / expense | ✗ | ✓ | ◐ via Hadirr | ✓ | ? | ✓ | ? | ◐ cash advance |
| Rekrutmen / ATS | ✗ | ✓ | ✓ | ? | ✓ | ✓ | ✓ | ✓ |
| Penilaian kinerja / KPI | ✗ | ✓ | ✓ paket | ✓ | ◐ | ✓ | ✓ | ? |
| Training / kompetensi | ✗ | ? | ✗ | ✓ | ? | ? | ✓ kursus | ✓ |
| Sertifikat + alert kedaluwarsa | ✗ | ? | ? | ? | ? | ? | ? | ✓ |
| Proyek/kapal + penugasan | ✓ | ? | ? | ? | ? | ◐ job code | ◐ project tracking | ✓ |
| Kru lepas / mitra | ✓ data | ? | ? | ? | ? | ✓ contractor | ? | ✓ |
| Biaya tenaga kerja per proyek | ✗ | ? | ? | ? | ? | ? | ◐ billable hours | ✓ crew cost |
| Batas jam kerja/istirahat (MLC) | ✗ | ? | ? | ? | ? | ? | ? | ✓ |
| Earned wage access / benefit | ✗ | ✓ | ✓ via Payuung | ? | ? | ✓ benefits | ✓ benefits | ? |
| Model harga | — | per kontrak, Rupiah | Rp12.500–20.000 /karyawan/bulan | paket modul | custom | modular, per karyawan, USD | per karyawan, USD | flat bulanan, EUR |

Catatan penting:

- **Klaim vendor belum diuji.** Contoh: review pengguna menyebut fitur live attendance Talenta sering bermasalah dan kustomisasi komponen payroll terbatas. [EXT]
- Talenta sendiri menyebut GPS tidak terdeteksi saat offline. Jadi offline attendance mereka tidak memvalidasi lokasi saat itu. [EXT]
- Sel "?" berarti tidak ditemukan dalam riset ini, **bukan** berarti tidak ada.

## 6. Gap analysis dan prioritas [INF]

Prioritas mempertimbangkan nilai bisnis, dependency (INTEGRATED-BACKLOG §2), dan risiko. Semua butuh change + approval owner sebelum implementasi.

| # | Gap | Dampak | Dependency | Gate owner | Usulan prioritas |
|---|---|---|---|---|---|
| G1 | Perbaiki kelemahan QR (expiry, base URL, verifikasi identitas, geofence) | Keamanan data absensi; prasyarat jualan | — | security-sensitive | **P0** |
| G2 | Payroll inti (komponen gaji, periode, kunci payroll, tunjangan lapangan) | Pembeda utama semua HRIS lokal; tanpa ini Kruhub = app absensi | absensi, cuti, lembur, shift | scope | **P1** |
| G3 | PPh 21 TER + Desember Pasal 17, BPJS, e-Bupot | Wajib untuk payroll Indonesia | G2 | scope; verifikasi aturan resmi terbaru | **P1** |
| G4 | Slip gaji di ESS mobile + PDF | Fitur ESS paling dipakai karyawan | G2 | scope | **P1** |
| G5 | Rentang laporan `from`/`to` + export CSV/XLSX | Periode payroll (mis. 26–25) | — | — | **P1** (sudah EPIC #23) |
| G6 | Honorarium mitra harian + biaya tenaga kerja per proyek/kapal | Nilai jual untuk niche offshore | G2, migrasi `010` | scope | **P2** |
| G7 | Sertifikat & kompetensi dengan alert kedaluwarsa; blokir penugasan bila sertifikat habis | Pembeda vs HRIS lokal; standar di crew mgmt | penugasan | scope | **P2** |
| G8 | Anti-fraud: face recognition + liveness, deteksi fake GPS/root | Standar pasar lokal | ESS | **biaya SDK**; data biometrik (§7) | **P2** |
| G9 | Absensi offline + sync berintegritas | Wajib untuk kapal/offshore/tambang | ESS | scope | **P2** |
| G10 | Push notification server | Pengingat andal, approval cepat | — | biaya | P3 |
| G11 | Reimbursement / cash advance | Umum di lapangan | G2 | scope | P3 |
| G12 | Rekrutmen, kinerja, training | Kelengkapan HRMS | — | scope | P3 / DEFER |
| G13 | Batas jam kerja & istirahat (gaya MLC) untuk shift panjang | Keselamatan kru offshore | shift | aturan bisnis | P3 |

**Bukan gap, melainkan keunggulan yang perlu dijaga [OBS]:** aturan sesi shift lintas tengah malam yang eksplisit, penugasan per proyek/kapal, pemisahan karyawan internal vs kru mitra tanpa mengubah tabel `users`, dan checkpoint.

## 7. Regulasi yang memengaruhi roadmap

| Regulasi | Ringkasan | Implikasi untuk Kruhub [INF] |
|---|---|---|
| PP 58/2023 (PPh 21 TER), berlaku 1 Januari 2024 [EXT] | TER bulanan untuk Januari–November dikalikan penghasilan bruto; Desember memakai tarif Pasal 17 dan menghitung selisih setahun. Ada TER harian untuk pegawai tidak tetap. Kategori A/B/C/D berdasarkan status PTKP. | Payroll harus mendukung dua metode (TER dan Pasal 17), kategori PTKP, serta TER harian untuk kru lepas/harian. Tabel tarif wajib diambil dari lampiran resmi, bukan dari memori model (INTEGRATED-BACKLOG §3). |
| UU 27/2022 (PDP), berlaku penuh 17 Oktober 2024 [EXT] | Data biometrik termasuk data pribadi **spesifik**. | Face recognition (G8) memproses data spesifik: perlu dasar pemrosesan/persetujuan yang jelas, minimisasi (template, bukan foto mentah bila bisa), retensi, dan kemungkinan penilaian dampak. Foto absen yang sudah ada juga harus ditinjau (CONSTITUTION §4). |
| BPJS Kesehatan & Ketenagakerjaan | Iuran dan pelaporan (Talenta mendukung pelaporan via SIPP) [EXT] | Tarif dan batas upah wajib diverifikasi dari sumber resmi terbaru sebelum spec. Tidak ditulis di dokumen ini. |
| STCW, MLC 2006 (maritim) [EXT] | Sertifikat pelaut; batas jam kerja/istirahat. | Relevan bila Kruhub menyasar operator kapal. Perlu konfirmasi owner apakah target pasar mencakup pelaut berbendera, atau hanya kru proyek offshore. |

## 8. Positioning yang diusulkan [INF]

> **Kruhub: HRIS untuk tenaga kerja proyek dan lapangan di Indonesia** — absensi yang tahan kondisi lapangan, shift 24/7, penugasan proyek/kapal, kru mitra, sertifikat, dan payroll yang patuh PPh 21/BPJS dalam satu sistem.

Alasan:

1. Bersaing langsung sebagai HRIS umum melawan Talenta/Gadjian butuh payroll + kepatuhan + anti-fraud sekaligus; jarak fitur saat ini besar.
2. Dukungan PPh 21/BPJS tidak ditemukan pada crew management global yang dikaji, dan salah satunya dihargai dalam EUR.
3. Kode Kruhub sudah punya fondasi niche itu (migrasi `010`, shift lintas tengah malam, checkpoint).

Positioning ini adalah usulan. Keputusan target pasar adalah milik owner (CONSTITUTION §7).

## 9. Pertanyaan untuk owner

1. Target pasar utama: HRIS umum UMKM, atau tenaga kerja proyek/lapangan/offshore (§8)?
2. Apakah payroll (G2–G4) masuk scope fase berikutnya? Siapa sumber aturan komponen gaji dan tunjangan lapangan?
3. Apakah anggaran tersedia untuk SDK face liveness (G8)? Apakah data biometrik boleh diproses sama sekali?
4. Apakah kru mitra dibayar harian (TER harian) atau per proyek?
5. Apakah Kruhub perlu mendukung pelaut dengan kewajiban STCW/MLC, atau cukup sertifikat kerja umum (diver, NDT, rigging)?
6. Kapan rebranding ke Kruhub (nama repo, bundle ID mobile, domain) dijadwalkan? Itu perubahan terpisah.

## 10. Sumber

HRIS Indonesia:

- Mekari Talenta — beranda, harga, payroll, absensi mobile, liveness: https://www.talenta.co/ · https://talenta.co/en/harga · https://www.talenta.co/fitur/aplikasi-payroll · https://www.talenta.co/solusi/absensi-mobile/ · https://www.talenta.co/software-hris-indonesia/ · https://www.talenta.co/en/features/attendance-management-software/liveness-validation/
- Review Mekari Talenta (Jibble): https://www.jibble.io/id/review/mekari-talenta
- Gadjian — FAQ, fitur, integrasi, harga: https://gadjian.com/faq · https://gadjian.com/features · https://gadjian.com/features/integrasi · https://www.gadjian.com/pricing
- LinovHR — FAQ modul, time module, mobile attendance: https://linovhr.com/en/faqs/faq-product-modules-and-features/ · https://linovhr.com/en/time-module/ · https://www.linovhr.com/en/features/modul-mobbile-attendance
- GreatDay HR: https://softwarefinder.com/hr/greatday-hr · https://www.industry.co.id/read/110394/cegah-risiko-pemalsuan-absensi-karyawan

Global:

- Rippling: https://www.rippling.com/pricing · https://www.rippling.com/en-GB/pricing · https://gusto.com/resources/guides/switch-payroll-providers/rippling-pricing
- BambooHR: https://www.bamboohr.com/pricing/d1 · https://bamboohr.com/pricing-international · https://www.bamboohr.com/pricing/r1

Crew management:

- RiteCrew: https://www.capterra.com/p/10043351/RiteCrew/
- OceaniQ Crew Manager: https://oceaniqhub.odoo.com/crewmanager
- RadiantFleet offshore: https://radiantfleet.com/industries/offshore/
- smartPAL Crewing: https://www.mariapps.com/ship-crew-management-software/
- Navatom (STCW/MLC): https://navatom.com/blog/crew-management-software-ships

Regulasi:

- PP 58/2023 (DJP): https://pajak.go.id/id/artikel/mengulik-pp-582023-ter-dan-perhitungan-pph-yang-lebih-simpel · https://pajak.go.id/sites/default/files/2024-02/Leaflet%20PPh%2021%20TER.pdf · https://www.pajak.go.id/index.php/id/artikel/simpel-pakai-ter-begini-penjelasannya
- UU 27/2022 PDP: https://id.wikisource.org/wiki/Undang-Undang_Republik_Indonesia_Nomor_27_Tahun_2022 · https://www.hukumonline.com/berita/a/uu-pdp-berlaku--appdi-bakal-perkuat-praktisi-pelindungan-data-pribadi-lt6719e9bd2c1ca?page=all
