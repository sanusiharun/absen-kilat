# Deploy admin & mobile (web) ke Vercel

Repo ini monorepo. Di Vercel dibuat **dua project** dari repo yang sama, masing-masing dengan
*Root Directory* berbeda. Backend Go (`backend/`) **tidak** ikut ke Vercel: tetap jalan di VPS
(SQLite + folder `uploads/` butuh disk permanen yang tidak dimiliki Vercel).

```
Browser ──https──> admin (Vercel, Next.js) ──rewrite /api/v1, /uploads──> backend Go (VPS)
Browser ──https──> mobile web (Vercel, Expo static) ──https──> API (lihat opsi A/B)
```

## Prasyarat: backend bisa dijangkau dari internet

Vercel memanggil backend dari server mereka, jadi `localhost`/`127.0.0.1` tidak bisa dipakai.

- **Disarankan:** beri backend domain HTTPS, mis. `api.domainanda.com`, lewat Caddy di VPS
  (`reverse_proxy localhost:8090`). Ini tindakan di VPS/DNS, di luar PR ini.
- **Sementara:** `http://IP-VPS:8090` dengan port 8090 dibuka di firewall. Lalu lintas
  Vercel→VPS tidak terenkripsi (password & token lewat HTTP polos), jadi jangan dipakai lama.

## Project 1 — Admin (Next.js)

1. Vercel → **Add New… → Project** → import `sanusiharun/absen-kilat`.
2. **Root Directory:** `admin`
3. **Framework Preset:** Next.js (terdeteksi otomatis; `admin/vercel.json` juga menetapkannya).
4. Build/Install/Output: biarkan default (sudah diatur `admin/vercel.json`).
5. **Environment Variables** (Production + Preview):

   | Nama | Nilai contoh | Keterangan |
   |---|---|---|
   | `API_ORIGIN` | `https://api.domainanda.com` | Origin backend, **tanpa** `/api/v1`. Wajib. |
   | `NEXT_PUBLIC_API_URL` | *(kosongkan)* | Biarkan kosong supaya browser memakai `/api/v1` di domain admin. |

6. **Deploy.** Cek `https://<domain-admin>/healthz` → harus dijawab backend.

`API_ORIGIN` dibaca saat build (rewrite di `admin/next.config.ts`). Setelah mengubahnya,
lakukan **Redeploy**.

## Project 2 — Mobile versi web (Expo)

Yang dideploy ke Vercel adalah **versi web** aplikasi Expo (`expo export --platform web`, SPA).
Aplikasi Android/iOS tetap dibangun lewat Expo/EAS, bukan Vercel.

1. Vercel → **Add New… → Project** → import repo yang sama sekali lagi.
2. **Root Directory:** `mobile`
3. **Framework Preset:** Other (`mobile/vercel.json` sudah mengatur build `npm run build:web`,
   output `dist`, dan fallback SPA ke `index.html`).
4. **Environment Variables** (Production + Preview). Harus **https**, karena browser memblokir
   panggilan `http` dari halaman `https`:

   **Opsi A (disarankan) — langsung ke domain HTTPS backend**

   | Nama | Nilai |
   |---|---|
   | `EXPO_PUBLIC_API_URL` | `https://api.domainanda.com/api/v1` |
   | `EXPO_PUBLIC_API_ROOT` | `https://api.domainanda.com` |

   **Opsi B (sementara, bila backend belum punya HTTPS) — lewat proxy admin**

   | Nama | Nilai |
   |---|---|
   | `EXPO_PUBLIC_API_URL` | `https://<domain-admin>/api/v1` |
   | `EXPO_PUBLIC_API_ROOT` | `https://<domain-admin>` |

   Backend sudah mengizinkan CORS dari origin mana pun (token bearer, tanpa cookie), jadi tidak
   ada perubahan backend untuk opsi A maupun B.

5. **Deploy.** Variabel `EXPO_PUBLIC_*` ditanam ke bundle saat build, jadi setiap perubahan
   butuh **Redeploy**.

## Hal yang perlu diketahui

- **Rate limit login per IP (opsi B dan admin).** Backend membatasi login 10×/menit per IP. Lewat
  proxy Vercel, backend melihat IP server Vercel, bukan IP pengguna, sehingga saat jam absen
  ramai karyawan bisa saling memblokir. Karena itu mobile sebaiknya memakai opsi A. Untuk admin
  (pengguna sedikit) dampaknya kecil. Mempercayai `X-Forwarded-For` dari Vercel lewat
  `TRUSTED_PROXIES` adalah perubahan keamanan dan butuh keputusan owner.
- **Ukuran upload.** Foto dikompres di klien sebelum dikirim. Bila upload lewat proxy Vercel
  gagal untuk file besar, pakai opsi A (langsung ke backend).
- **Kamera & GPS** di versi web hanya jalan di HTTPS (domain Vercel sudah HTTPS).
- **Tidak ada secret** yang perlu disimpan di Vercel; semua variabel di atas bersifat publik/URL.

## Cek lokal sebelum deploy

```sh
cd admin  && API_ORIGIN=http://127.0.0.1:8090 npm run build
cd mobile && EXPO_PUBLIC_API_URL=https://contoh/api/v1 EXPO_PUBLIC_API_ROOT=https://contoh npm run build:web
```

Template variabel: `admin/.env.example`, `mobile/.env.example`.
