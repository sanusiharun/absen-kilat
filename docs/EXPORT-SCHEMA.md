# Kontrak export laporan kehadiran

Dokumen ini menetapkan kontrak export laporan kehadiran. Semua batas tanggal dan
tanggal lokal hasil export menggunakan zona waktu bisnis wajib `Asia/Jakarta`,
terlepas dari konfigurasi zona waktu VPS atau proses API.

## Endpoint dan akses

```http
GET /api/v1/admin/reports/export?from=YYYY-MM-DD&to=YYYY-MM-DD&format=csv
Authorization: Bearer <access-token>
```

Permintaan harus melewati ketiga pemeriksaan berikut:

1. bearer access token yang valid;
2. akun aktif dengan role `super_admin` atau `hr`; dan
3. effective permission `menu.laporan.export`.

Template permission bawaan memberi permission tersebut kepada `super_admin` dan
`hr`, tetapi assignment role maupun override per pengguna dapat mengubah effective
permission. Tanpa token yang valid responsnya `401`; akun yang tidak aktif, role
lain, atau pemanggil tanpa permission mendapat `403`.

Saat ini route export **tidak dapat dipanggil oleh supervisor**, meskipun service
di bawah handler mempunyai dukungan dan pengujian scope bawahan langsung. Karena
role middleware menolak supervisor lebih dahulu, kontrak HTTP yang tersedia saat
ini hanya export seluruh perusahaan untuk `super_admin`/`hr`; endpoint ini tidak
menyediakan filter pegawai atau tim.

### Query parameter

| Parameter | Wajib | Nilai | Perilaku |
| --- | --- | --- | --- |
| `from` | ya | tanggal `YYYY-MM-DD` | Hari pertama, inklusif, dalam zona waktu bisnis `Asia/Jakarta`. |
| `to` | ya | tanggal `YYYY-MM-DD` | Hari terakhir, inklusif, dalam zona waktu bisnis `Asia/Jakarta`. Harus sama dengan atau setelah `from`. |
| `format` | tidak | `csv` atau `xlsx` | Kosong atau tidak diberikan berarti `csv`. Nilai lain ditolak. Nilai case-sensitive. |

Tidak ada parameter `type`, `user`, `team`, `status`, atau pagination pada
kontrak ini. Handler saat ini mengabaikan query parameter yang tidak dikenal;
misalnya `type=daily` tidak memilih bentuk laporan yang berbeda.

## Format respons berhasil

Kedua format mempunyai header, urutan kolom, baris data, dan pengurutan yang
sama. Baris diurutkan dari waktu kejadian terbaru ke terlama; ID menjadi
tie-breaker menurun bila waktunya sama.

| Format | Content-Type | Content-Disposition | Representasi |
| --- | --- | --- | --- |
| CSV | `text/csv; charset=utf-8` | `attachment; filename="absen-<from>_<to>.csv"` | CSV standar yang ditulis oleh Go `encoding/csv`, termasuk quoting untuk koma, kutip, dan newline. Tidak ada BOM. |
| XLSX | `application/vnd.openxmlformats-officedocument.spreadsheetml.sheet` | `attachment; filename="absen-<from>_<to>.xlsx"` | Satu worksheet bernama `Kehadiran`; seluruh cell ditulis sebagai inline string literal. |

Respons kosong tetap berstatus `200` dan hanya memuat header. XLSX memakai tipe
cell string untuk semua kolom, termasuk `jarak_meter`; konsumen tidak boleh
mengasumsikan cell numerik.

## Schema kolom

Urutan berikut bersifat tetap dan sama untuk CSV dan XLSX.

| Posisi | Nama | Tipe wire | Boleh kosong | Arti dan nilai saat ini |
| ---: | --- | --- | --- | --- |
| 1 | `tanggal` | string tanggal `YYYY-MM-DD` | tidak untuk data valid | Tanggal lokal `Asia/Jakarta` dari waktu kejadian (`occurred_at`). Waktu/jam kejadian tidak diekspor. Jika timestamp tersimpan tidak dapat diurai sebagai RFC3339, nilai mentah diteruskan apa adanya. |
| 2 | `nip` | string | ya | Selalu kosong pada implementasi saat ini karena query export tidak mengambil NIP pengguna. Jangan gunakan sebagai identifier sampai kontrak dan implementasi diubah. |
| 3 | `nama` | string | mungkin | Nama pengguna pemilik record. |
| 4 | `email` | string | mungkin | Email pengguna pemilik record; ini adalah data pribadi dan bukan identifier immutable. |
| 5 | `tipe` | enum string | mungkin | `check_in` untuk masuk atau `check_out` untuk pulang. |
| 6 | `status` | enum string | mungkin | Status ketepatan waktu record: `on_time` atau `late`. Status ini berbeda dari status persetujuan. Early leave tidak menjadi nilai kolom ini. |
| 7 | `approval_status` | enum string | mungkin | Siklus persetujuan record: `pending`, `approved`, atau `rejected`. |
| 8 | `sumber` | enum string | mungkin | Cara record dibuat: `app` (aplikasi) atau `qr` (scan QR). Schema database juga mengizinkan `manual`, tetapi saat ini tidak ada alur yang menulisnya; override admin tidak mengubah `sumber`. |
| 9 | `perangkat` | string | ya | Identifier/deskripsi perangkat yang tersimpan pada record. |
| 10 | `ip` | string | ya | Alamat IP yang tersimpan pada record. |
| 11 | `jarak_meter` | string bilangan bulat desimal | ya | Jarak dalam meter dari lokasi geofence. Kosong bila jarak tidak tersimpan; tidak memuat satuan di dalam nilainya. |

Nilai kosong di atas adalah string kosong, bukan `null`. Implementasi mengambil
nilai enum dari data tersimpan dan tidak melakukan normalisasi tambahan saat
export.

### Keamanan nilai spreadsheet

Pada CSV, setiap nilai yang diawali `=`, `+`, `-`, `@`, tab, carriage return,
vertical tab, atau form feed diberi awalan apostrof (`'`) untuk menetralkan
formula spreadsheet. Karena itu nilai wire dapat berbeda satu karakter dari
nilai tersimpan. XLSX menulis seluruh cell sebagai inline string tanpa formula;
awalan apostrof tambahan tidak diterapkan pada XLSX.

## Semantik rentang dan zona waktu

### Sumber waktu

`occurred_at` pada absen dari aplikasi maupun scan QR diambil dari jam
**server** saat permintaan diproses, bukan dari jam HP atau browser pengguna.
Pengecualian: admin dapat mengganti `occurred_at` lewat override absensi; export
memakai nilai hasil override tersebut, dan kolom `sumber` tidak berubah.

`from` dan `to` adalah tanggal kalender inklusif. Query database memakai interval
setengah terbuka berikut setelah batas lokal dikonversi ke UTC:

```text
[from pukul 00:00 lokal, satu hari setelah to pukul 00:00 lokal)
```

Zona waktu tersebut wajib `Asia/Jakarta` (WIB, UTC+07:00). Implementasi export
tidak memakai zona waktu lokal runtime/host untuk batas query maupun kolom
`tanggal`. Karena itu record yang masuk pada suatu tanggal dan nilai `tanggal`
harus identik ketika proses berjalan, misalnya, di UTC atau zona non-Jakarta
lainnya.

Satu record menghasilkan satu baris. Pasangan check-in/check-out tidak digabung,
dan export tidak membuat ringkasan harian maupun per pengguna.

## Batas dan error HTTP

- Validasi menghitung `int((to - from).Hours() / 24) + 1` dalam
  `Asia/Jakarta` dan menolak hasil di atas 92. Ini berarti maksimum 92 tanggal
  kalender termasuk kedua batas; satu hari valid dan 93 hari ditolak.
- Data dibaca per 500 record sampai selesai, jadi hasil di atas 500 record tidak
  dipotong diam-diam.
- Plafon satu permintaan adalah 100.000 record. Jika total record yang cocok
  lebih besar, seluruh export ditolak; tidak ada file parsial.
- Tidak ada pagination yang dapat diatur klien.

Error menggunakan JSON envelope berikut, bukan CSV/XLSX:

```json
{
  "error": {
    "code": "VALIDATION_ERROR",
    "message": "validation error: field \"range\" — from dan to wajib diisi (YYYY-MM-DD)"
  }
}
```

| Kondisi | HTTP | `error.code` | Catatan |
| --- | ---: | --- | --- |
| `format` selain kosong, `csv`, atau `xlsx` | 400 | `BAD_REQUEST` | Pesan generik: `the request was malformed or contained invalid parameters`. |
| `from`/`to` hilang, format tanggal salah, `to < from`, rentang di atas 92 hari, atau total di atas 100.000 record | 422 | `VALIDATION_ERROR` | Pesan menyebut field dan alasan. Error plafon menyebut total aktual dan plafon. |
| Token hilang/tidak valid/kedaluwarsa | 401 | `UNAUTHORIZED` | JSON error envelope. |
| Akun/role/permission tidak memenuhi syarat | 403 | `FORBIDDEN` | JSON error envelope. |
| Kegagalan tak terduga sebelum file ditulis | 500 | `INTERNAL_SERVER_ERROR` | Detail internal tidak dikirim ke klien. |

Untuk CSV, status `200` dan header HTTP dikirim sebelum proses penulisan body.
Kegagalan I/O setelah itu hanya dicatat di log server dan koneksi/body dapat
berakhir tidak lengkap; status tidak dapat diubah menjadi JSON error. Konsumen
yang memerlukan jaminan integritas harus memvalidasi CSV lengkap dan jumlah
kolom setiap baris. XLSX dibangun di buffer sebelum header sukses ditulis, tetapi
kegagalan saat menyalin buffer ke koneksi juga hanya dapat dicatat setelah
respons dimulai.

## Contoh sintetis

Data berikut sepenuhnya sintetis dan tidak merepresentasikan pengguna produksi
(keputusan owner, issue #23 komentar `7450982579` item 10: contoh sintetis
cukup, baris produksi asli — disamarkan atau tidak — tidak pernah ditempel di
dokumen publik ini).

```csv
tanggal,nip,nama,email,tipe,status,approval_status,sumber,perangkat,ip,jarak_meter
2026-05-11,,Contoh Pegawai,pegawai.contoh@example.invalid,check_in,on_time,approved,app,Perangkat Contoh,192.0.2.10,12
2026-05-11,,Contoh Pegawai,pegawai.contoh@example.invalid,check_out,on_time,pending,app,Perangkat Contoh,192.0.2.10,
```

Contoh pemanggilan (ganti host dan token dengan nilai lingkungan sendiri):

```sh
curl --fail-with-body \
  -H 'Authorization: Bearer <access-token>' \
  -o absen-2026-05-01_2026-05-31.csv \
  'https://api.example.invalid/api/v1/admin/reports/export?from=2026-05-01&to=2026-05-31&format=csv'
```

## Versi schema dan perubahan

Schema di dokumen ini diberi label **export attendance v1**. Endpoint dan file
saat ini tidak mengirim nomor versi schema sebagai header, query parameter,
metadata, maupun kolom. Karena itu integrasi harus mengenali schema dari header
kolom persis dan memperlakukan ketidakcocokan sebagai error, bukan menebak posisi.

### Perubahan yang merusak

Perubahan berikut adalah breaking change dan memerlukan versi kontrak/endpoint
baru atau mekanisme negosiasi versi sebelum dirilis:

- menghapus, mengganti nama, mengurutkan ulang, atau mengubah arti/tipe kolom;
- mengubah nilai enum atau semantik kosong;
- mengubah batas tanggal, zona waktu, urutan baris, atau cakupan data;
- mengubah format default, quoting/escaping, worksheet, atau tipe cell XLSX; dan
- mulai mengisi `nip` jika konsumen lama mengandalkan nilai kosong.

Menambahkan kolom juga berpotensi mematahkan parser berbasis jumlah/posisi kolom;
perlakukan sebagai breaking kecuali versi baru atau capability negotiation sudah
tersedia. Perbaikan yang tidak mengubah wire contract tetap harus disertai test
regresi untuk header, nilai, format, limit, error, dan authorization.
