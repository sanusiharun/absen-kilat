# HRMS Engineering Baseline — AbsenKilat (stabilization freeze)

**Tanggal baseline:** 2026-11-30 (UTC)
**Repo:** `sanusiharun/absen-kilat`
**Baseline commit (main):** `c91fc7104628dce8152d171ca7082b7e2c0c369b`
**Freeze aktif:** `~/.hermes/projects/absen-kilat/FREEZE` (allowlist: corrective/stabilization saja)
**Deployment:** TIDAK ada deploy pada fase ini.

---

## 1. Verifikasi branch utama (bukti nyata)

Dijalankan pada worktree bersih di `origin/main` (`/tmp/wt-main`, detached, SHA di atas):

| Verifikasi | Perintah | Hasil |
|---|---|---|
| Static check | `go vet ./...` | exit 0 |
| Unit/integration | `TMPDIR=/dev/shm go test ./...` | `ok` untuk `authz`, `config`, `db`, `repo`, `service` (8.35 s), `transport` |
| Migrasi | `ls backend/internal/db/migrations/*.sql` | 20 berkas, `001`–`020`, **tidak ada versi duplikat** |
| Penerapan migrasi | bagian dari `go test ./internal/db/` | semua migrasi diterapkan berurutan pada DB uji |
| CI main | GitHub Actions pada merge terakhir | `success` (2026-11-29T07:08:41Z) |

Catatan: `TestSMTP_RequiresStartTLS` hanya gagal di sandbox yang memblokir socket loopback; di CI/normal lulus.

---

## 2. Status PR pada saat freeze

| PR | Branch | Head | CI | Review independen | Keputusan freeze |
|---|---|---|---|---|---|
| **#96** (S4, corrective) | `feat/shift-s4-fix` | `10a7679` | PASS | putaran 4: CHANGES (2 temuan konsistensi tulis/baca) | **fix round berjalan** → merge setelah PASS |
| **#104** (decodeJSON strict, **security-sensitive**) | `fix/decodejson-ioeof-strict` | `f789968` | PASS | review keamanan berjalan | **butuh approval owner** sebelum merge |
| **#102** (reminder E1) | `feat/reminder-pref` | `b31119c` | PASS | putaran 3 berjalan (fix round: jam + zona waktu + migration 022) | merge bila PASS |
| **#98** (S6 `/my/shift/today`) | `feat/shift-s6-today` | `314444c4` | PASS | putaran 4: 1 major (sesi anchor belum ditandai butuh tindakan) | **safe checkpoint** (lihat §6) |
| **#99** (streaming ekspor) | `feat/reporting-streaming` | `d04c24f` | PASS | CHANGES (keyset/ScopeTeam) | **safe checkpoint** — CONFLICTING vs #101 |

Sudah merged lebih dulu (tidak berubah): #97 (S5 roster), #100 (UI export CSV), #101 (export XLSX), #103 (klarifikasi batas `windowEnd`), #90–#94 (policy + shift + admin).

---

## 3. Freeze readiness checklist

| # | Kriteria | Status | Bukti |
|---|---|---|---|
| 1 | main stabil, CI PASS | **PASS** | §1 |
| 2 | Migrasi konsisten (tidak ada duplikat versi) | **PASS** | 20 migrasi, `001`–`020` unik |
| 3 | Tidak ada blocker keamanan kritis yang belum tertangani | **PASS (dengan catatan)** | #104 adalah hardening (strict JSON), bukan regresi terbuka; menunggu approval, bukan blocker main |
| 4 | Worker aktif direkonsiliasi | **PASS** | 0 worker aktif; 1 corrective berjalan (#96), 12 worktree dipetakan |
| 5 | Uncommitted changes | **PASS** | tidak ada worktree kotor pada item yang diklaim selesai (issue:39 = 4 berkas, diparkir eksplisit) |
| 6 | Unpushed commits | **PASS** | fix #102 (`b31119c`) dan #104 (`f789968`) sudah di-push; issue64 sinkron dengan #96 |
| 7 | Persistent task state konsisten | **PASS** | 21 item non-done dipetakan: 15 review, 5 blocked (keputusan owner), 1 running |
| 8 | Disk protection aktif & teruji | **PASS** | cron `a96fcf072877`, 3 tick berturut `completed`, tanpa spam; acceptance `PASS=23` |
| 9 | Workspace lifecycle teruji | **PASS** | registry aktif, cleanup 1.5 GB → 45 MB, `eligible: []`, acceptance `PASS=28` |
| 10 | Branch-aware dispatch aktif | **PASS** | preflight corrective memakai head PR (bukan main); acceptance `PASS=14` |
| 11 | Development freeze ditegakkan | **PASS** | dispatch menolak item non-allowlist (exit 23) |
| 12 | Deployment | **N/A** | tidak ada deploy pada fase ini |

---

## 4. Keputusan owner yang mengikat (sudah tercatat)

1. **Batas keras `windowEnd`** — check-out di luar `end+2j` **ditolak**; sesi tetap terbuka & bertanda butuh tindakan (`docs/reengineering/features/shift-crossing-session-rule.md`, PR #103).
2. **Autonomy §8/§9** — PR rutin in-scope boleh agent review+merge bila CI PASS, acceptance PASS, tanpa blocker keamanan; security/deploy/credential/biaya/scope/runtime gate tetap milik owner.
3. **BOOST MODE** — tick 5 menit, laporan 2 jam, critical segera; laporan wajib snapshot aktual + dedup by run-id/signature.
4. **Executor ladder** — claude → codex → hermes, failover/failback deterministik, reset time persisten.
5. **Branch-aware dispatch** — corrective memakai head branch PR; feature memakai main/dependency; tanpa force push.
6. **Resource lifecycle** — cache bersama, cleanup hanya regenerable & tidak aktif, disk 75/85/90%, suspend dispatch pada 90%/<5 GB.
7. **Development freeze** — tidak ada fitur bisnis baru sampai baseline divalidasi & disetujui.

---

## 5. Remaining backlog (21 item, apa adanya)

### 5.1 Menunggu keputusan owner (5) — `blocked`

| Item | Inti keputusan |
|---|---|
| `task:roster-overlap-rule` | Terima / tolak overlap penugasan pada tanggal & shift sama |
| `task:early-leave-grace-decision` | Grace pulang cepat 0 / 15 menit / per lokasi |
| `task:identity-c3-provenance` | Provenance login (security-sensitive) — sekarang / versi admin saja / tunda |
| `task:stale-open-session-policy` | Sesi terbuka basi: biarkan bertanda / tutup otomatis `end+2j` / tutup 24 jam |
| `task:admin-role-gate-supervisor` | Buka `/admin/*` untuk supervisor ter-scope / tertutup / hanya laporan |

Rincian opsi + rekomendasi: `~/.hermes/projects/absen-kilat/decision-package.md` (juga diposting di EPIC #60).

### 5.2 Pekerjaan corrective/stabilization (aktif)

| Item | Status | Keterangan |
|---|---|---|
| `issue:64` (#96) | running | fix round 2 temuan putaran 4: check-in 07:00 setelah check-out malam, pembacaan anchor+2 |
| `pr-review:102` (#102) | review → heading merge | fix round sudah di-push `b31119c` |
| `pr-review:98` (#98) | checkpoint | 4 commit pemulihan (penanda `needs_action`) belum masuk PR — lihat §6 |

### 5.3 Fitur tertunda karena freeze (bukan blocker)

`issue:37` (docs kontrak export), `issue:39`/`issue:40` (reminder mobile), `issue:53` (role kustom), `issue:67` (S7 lembur–checkpoint: ada di worktree, 3 commit, belum PR), `task:reporting-streaming` (#99 streaming), `task:attendance-shift-id-populate`, `shift-today-employee-permission` (butuh keputusan RBAC).

---

## 6. Acceptance gap & known defects

1. **#98 (S6)** — temuan review putaran 4 belum ditutup: sesi anchor yang melewati `windowEnd` hanya menghasilkan galat umum, belum **ditandai butuh tindakan**; tes SQLite untuk penanda itu belum ada. Pekerjaan pemulihan (4 commit di worktree `pr-review98`, termasuk `a4f3bf2`) **disimpan** dan sudah di-push ke `wip/pr-review98-recovered`, tetapi belum digabung ke `feat/shift-s6-today` karena riwayatnya divergen (4 ahead / 6 behind).
2. **#99 (streaming)** — konflik nyata dengan #101 pada `admin_handler.go` (pilihan `format=csv|xlsx` vs jalur streaming). Recovery otomatis ditolak (aman), perlu penyelesaian manual/semi-otomatis.
3. **S7 (`issue:67`)** — versi awal adalah dead code (tidak tersambung ke jalur lembur). Perbaikan ada di worktree (3 commit) tetapi belum di-PR; aturan bisnis lembur (pembulatan/batas) belum diputuskan owner.
4. **`early_leave`** — tetap flag turunan; menjadi kolom status butuh migrasi pelebaran CHECK (belum dilakukan, sesuai keputusan).
5. **Grup akses admin** — supervisor mendapat 403 pada `/admin/*` (butuh keputusan §5.1).
6. **`wip/pr-review98-recovered`** dan beberapa branch `wt/absen-kilat/*` hanya ada di lokal/remote branch, bukan di main — sengaja diparkir, tidak dibuang.

---

## 7. Resume instructions (setelah owner menyetujui)

### 7.1 Membuka freeze

```bash
# nonaktifkan guard (pilih salah satu)
rm ~/.hermes/projects/absen-kilat/FREEZE
# atau longgarkan allowlist:
python3 - <<'PY'
import json, os, pathlib
p = pathlib.Path(os.path.expanduser("~/.hermes/projects/absen-kilat/FREEZE"))
d = json.loads(p.read_text()); d["allowlist"] = ["*"]; p.write_text(json.dumps(d, indent=2))
PY
```

### 7.2 Melanjutkan item corrective (branch-aware)

```bash
~/.hermes/scripts/worker_dispatch.sh --project absen-kilat --repo /home/ubuntu/absen-kilat \
  --item pr-review:98 --target-branch feat/shift-s6-today --mode corrective \
  --max-parallel 2 --test-cmd 'cd backend && go vet ./... && go test ./...'
```

Base **wajib** head branch PR (bukan `main`) untuk corrective; preflight akan menolak bila branch tidak ada / remote bergerak, dan postflight menahan push bila ada penghapusan/revert/out-of-scope.

### 7.3 Menutup #98 dan #99

- **#98**: jalankan corrective worker dengan feedback `feedback/issue66.md` (penanda butuh tindakan + tes), atau cherry-pick `a4f3bf2` ke `feat/shift-s6-today` lalu selesaikan konflik secara manual. Setelah itu review independen → merge.
- **#99**: rebase `feat/reporting-streaming` ke `main`, pertahankan jalur XLSX dari #101 **dan** streaming CSV per halaman, lalu review ScopeTeam + keyset pagination.

### 7.4 Merge policy yang berlaku

CI PASS + acceptance PASS + review independen PASS + tanpa blocker keamanan → boleh agent merge.
**#104 wajib approval owner** (security-sensitive). Deploy tetap butuh approval owner.

### 7.5 Operasional

```bash
# health/proteksi
python3 ~/.hermes/scripts/resource_lifecycle.py disk
bash ~/.hermes/scripts/resource_disk_monitor_acceptance.sh   # PASS=23
bash ~/.hermes/scripts/resource_lifecycle_acceptance.sh      # PASS=28
bash ~/.hermes/scripts/branch_preflight_acceptance.sh        # PASS=14
# koordinator
hermes cron list | grep -i absenkilat
```

---

## 8. Arah berikutnya (belum dimulai — menunggu approval)

Setelah baseline ini divalidasi (ChatGPT) dan disetujui owner: **hold product development AbsenKilat**, lalu bangun **engineering-platform MVP** dengan pendekatan **Extract → Validate → Reuse**, memakai AbsenKilat sebagai *reference implementation* dan *pilot consumer*.

Bahan Extract yang sudah terbukti di AbsenKilat: `branch_preflight.py` (branch-aware dispatch), `resource_lifecycle.py` + monitor (resource lifecycle), `executor_failover.py` (executor ladder), `worker_dispatch.sh` (dispatch/queue/backlog), `coord.py` (task state + report dedup), pola acceptance script (deterministik, tanpa LLM).

---

## 9. Reconciliation log (diisi saat freeze dimulai, 2026-11-30)

Tindakan nyata yang dilakukan pada fase stabilisasi:

| # | Temuan | Tindakan | Bukti |
|---|---|---|---|
| 1 | 12 worktree dengan commit belum di-push | dipetakan; yang punya PR dipush ke branch PR-nya | `feat/reminder-pref` `cddfed9..b31119c`; `fix/decodejson-ioeof-strict` `8d472cd..f789968` |
| 2 | Fix #102 tertinggal di worktree (4 commit) | cherry-pick commit fix ke branch PR + tes penuh | `b31119c`, semua paket `ok` |
| 3 | #104 hanya memperbaiki helper, 19 call site masih decoder lama | **blocker** dari review keamanan; fix round dijalankan (base = head PR) | `preflight_ok base=f789968 mode=corrective` |
| 4 | #96 fix round pertama menghasilkan 0 commit walau worker mengklaim tuntas | diklaim tidak responsif terhadap 2 temuan putaran 4 → item dikembalikan ke antrean, **tidak di-merge** | `committed=0`, `test_rc=0` |
| 5 | Freeze perlu ditegakkan tanpa menghentikan corrective | guard di `worker_dispatch.sh`: item non-allowlist → exit 23 + status `blocked` | uji: `issue:37` ditolak, `decodejson-ioeof-strict` lolos setelah allowlist |
| 6 | Baseline doc butuh jalur validasi independen | PR #105 merged (`89cd478`) + permintaan validasi ke ChatGPT di PR | komentar `7268594211` |

### Keputusan checkpoint (bukan merge)

- **#96** — 2 temuan putaran 4 **masih terbuka**: (a) check-in shift biasa pukul **07:00** setelah check-out malam 06:10 dapat tersimpan lewat jalur kalender lalu dibuang filter saat check-out berikutnya; (b) pembacaan sesi hanya anchor & anchor+1 padahal resolver mendukung anchor+2 (shift 23:00–22:30). Kode saat ini **tidak di-merge**; main tetap pada perilaku S4 yang sudah ada.
- **#98** — kerja pemulihan (penanda `needs_action`) tersimpan di `wip/pr-review98-recovered`; belum digabung karena divergen 4 ahead / 6 behind.
- **#99** — konflik nyata dengan #101 (`admin_handler.go`), menunggu penyelesaian manual.

### Status PR saat dokumen ini diperbarui

`#96` 10a7679 (checkpoint) · `#98` 314444c4 (checkpoint) · `#99` d04c24f (conflict) · `#102` b31119c (fix round 3 berjalan) · `#104` f789968 (fix round keamanan berjalan, **butuh approval owner**).

**Credit Scoring tidak dimulai.**
