# HRMS Engineering Baseline v2 — AbsenKilat (final stabilization, code freeze)

**Tanggal:** 2026-11-30 (UTC)
**Repo:** `sanusiharun/absen-kilat`
**Baseline main SHA:** `84cf620120a81ed2ff2ba6862c6f0be55a751e61` (main setelah #96 merged; #104 masih menunggu approval owner)
**Freeze:** `~/.hermes/projects/absen-kilat/FREEZE` (fitur bisnis baru diblokir, corrective/stabilization diizinkan)
**Deployment:** TIDAK ada. **Billing tambahan:** TIDAK ada. **Credit Scoring:** TIDAK dimulai.

---

## 1. Verifikasi teknis (dijalankan pada main, bukan klaim)

| Verifikasi | Perintah | Hasil |
|---|---|---|
| Static analysis | `go vet ./...` | exit 0 |
| Regression suite | `TMPDIR=/dev/shm go test ./...` | `ok` 6/6 paket: `authz`, `config`, `db`, `repo`, `service` (~7 s), `transport` |
| Migrasi | `ls backend/internal/db/migrations/*.sql` | **22 berkas**, versi `001`–`022`, **tidak ada duplikat**, diterapkan berurutan oleh tes DB nyata |
| CI main | GitHub Actions `main` | `success` pada commit merge `84cf6201` |
| Frontend | CI job `frontend` (lint/build) | `pass` |

---

## 2. Status penyelesaian produk per module

| Module | Fitur | Status | Bukti |
|---|---|---|---|
| **Absensi inti** | check-in/out, today, riwayat, geofence, QR, device | **SELESAI** | issue #56–#59 (Phase baseline) + tes repo/transport |
| **Shift 24/7 (S1–S7)** | S1 migrasi+domain, S2 service/repo/CRUD, S3 telat & early-leave, S4 lintas tengah malam (**merged `84cf620`**), S5 roster + UI | **SELESAI kecuali S6/S7** | PR #86–#98; issue #61, #62, #63, **#64**, #65 closed |
| — S6 `/my/shift/today` | endpoint + kartu mobile | **CHECKPOINT** (#98) | branch `feat/shift-s6-today @314444c4`, pekerjaan pemulihan `wip/pr-review98-recovered @a4f3bf2` |
| — S7 lembur–checkpoint | kaitan shift ↔ lembur ↔ checkpoint | **BELUM** (di luar freeze) | worktree `issue67` 3 commit, aturan bisnis lembur belum diputuskan owner |
| **Akses menu (M1–M10)** | registry, migrasi, resolver, `/me/permissions`, UI checkbox, matriks aksi, akses efektif, guard owner, design doc | **SELESAI** kecuali M10 | issue #44–#52 closed; #53 (role kustom) backlog P2 |
| **Reporting (D1–D4)** | CSV harian/per pegawai, XLSX, kontrak dokumen, tombol export UI | **SELESAI** kecuali D3 | #35, #36, #38 closed (PR #100, #101); #37 (docs kontrak export) backlog |
| **Reminder (E1–E4)** | preferensi backend (jam/zona, default nonaktif) | **E1 SELESAI**, E2–E4 belum | #39 closed (PR #102) |
| **Checkpoint/regularisasi (B1–B6)** | migrasi, service, endpoint, approval, layar mobile, antrean admin | **BELUM** (backlog) | issue #27–#32 |
| **Tim/manager (C1–C2)** | GET absensi tim, halaman "Tim Saya" | **BELUM** (backlog) | issue #33–#34 |
| **Jendela absensi (A1–A3)** | mode off/mark/block, grace, halaman pengaturan | **BELUM** (backlog) | issue #25–#26 |
| **Security hardening** | strict JSON decode (tolak trailing/duplikat/garbage) | **SIAP MERGE, menunggu approval owner** | PR #104 head `f41fa9c3`, review PASS |
| **Engineering capabilities** | branch-aware dispatch, resource lifecycle, disk monitor, executor failover, coordinator | **SELESAI + acceptance** | §7 |

---

## 3. Remaining backlog (semua item non-done, apa adanya)

### 3.1 Menunggu keputusan owner (6)
| Item | Keputusan yang diminta |
|---|---|
| `task:roster-overlap-rule` | terima/tolak overlap penugasan |
| `task:early-leave-grace-decision` | grace pulang cepat 0/15 menit/per lokasi |
| `task:identity-c3-provenance` | provenance login (security) — sekarang/versi admin/tunda |
| `task:stale-open-session-policy` | sesi terbuka basi: biarkan bertanda / tutup end+2j / tutup 24 jam |
| `task:admin-role-gate-supervisor` | akses supervisor ke `/admin/*` (buka ter-scope / tertutup / hanya laporan) |
| **PR #104 merge** | approval merge security-sensitive @ `f41fa9c3` |

### 3.2 Fitur tertunda karena freeze (13)
`issue:25` mode jendela absensi · `issue:26` pengaturan frontend · `issue:27–32` checkpoint B1–B6 · `issue:33–34` tim manager C1–C2 · `issue:37` docs kontrak export · `issue:40/#41` reminder mobile · `issue:53` role kustom · `issue:67` S7 · `task:attendance-shift-id-populate` · `shift-today-employee-permission`

### 3.3 Checkpoint (bukan backlog biasa)
`issue:66` (#98 S6) · `task:reporting-streaming` (#99) — lihat §4.

---

## 4. Acceptance gap & known defects

| # | Item | Sifat | Detail | Rencana |
|---|---|---|---|---|
| 1 | **#98 (S6)** | acceptance gap | Penanda `needs_action` untuk sesi anchor yang melewati `windowEnd` belum ada; tes SQLite penanda belum ada | resume via `checkpoint-98.md` |
| 2 | **#99 (streaming)** | defect + konflik | Paginasi masih `OFFSET` (baris bisa terlewat/duplikat pada data berubah); konflik dengan #101 di `admin_handler.go` (format xlsx vs streaming) | resume via `checkpoint-99.md` |
| 3 | **S7 lembur** | tech debt | `shift_overtime.go` versi awal adalah dead code; perbaikan ada di worktree (3 commit) tanpa PR; aturan pembulatan lembur belum diputuskan | setelah keputusan owner |
| 4 | **`early_leave`** | tech debt | masih flag turunan; jadi kolom status butuh migrasi pelebaran CHECK | keputusan owner (#2) |
| 5 | **Supervisor `/admin/*`** | defect RBAC | `RequireRole(super_admin,hr)` → supervisor 403 sebelum handler; ScopeTeam tak terpakai di UI admin | keputusan owner (#5) |
| 6 | **`wip/pr-review98-recovered`** | tech debt | branch pemulihan (4 commit) divergen 4 ahead / 6 behind dari branch PR | digabung saat resume #98 |
| 7 | **`CUTOFF_HOUR` legacy** | tech debt | fallback lama masih dipakai saat tanpa penugasan shift (sengaja dipertahankan, §6 aturan sesi) | jangan dihapus tanpa migrasi data |

---

## 5. Outstanding owner decisions (ringkas)

1. **Approval merge #104** (security-sensitive) @ `f41fa9c3` — satu-satunya gate teknis yang tersisa.
2. Lima keputusan aturan bisnis/RBAC di §3.1 (`decision-package.md`).
3. **Final freeze approval** setelah validasi ChatGPT → memulai engineering-platform MVP.

Keputusan yang sudah mengikat & tercatat: batas keras `windowEnd` (PR #103), AUTONOMY_POLICY §8/§9, BOOST MODE (tick 5 menit/laporan 2 jam), executor ladder claude→codex→hermes, branch-aware dispatch, resource lifecycle, development freeze.

---

## 6. Worker & workspace reconciliation

- **Worker aktif:** 0 (semua run selesai; run terakhir `20261130T044746Z-issue64` exit 0).
- **Worktree:** 12 tersisa di `~/.hermes/workers/absen-kilat/worktrees/`; 9 worktree lain sudah dibersihkan setelah evidence (1.5 GB → 45 MB) karena branch-nya sudah di main & tidak dipakai PR terbuka.
- **Dilindungi (tidak dibersihkan):** worktree dengan uncommitted changes, commit belum di-push, atau head dipakai PR terbuka (`issue64`, `issue66`, `pr-review98`, `pr-review102`, `decodejson-ioeof-strict`, `issue39`, `issue53`, `issue67`, `taskreporting-streaming`, `pr98-shift-today-error-path`, `taskattendance-shift-id-populate`, `issue37`).
- **Persistent state:** `coordinator.db` (backlog + comments), `~/.hermes/resource_state.db` (registry resource), `~/.hermes/preflight/records` (base SHA preflight), `~/.hermes/evidence/absen-kilat/` (acceptance evidence), `reports_sent.jsonl` (dedup laporan).
- **Unpushed commits:** seluruh kerja relevan sudah dipush ke branch PR masing-masing: `feat/shift-s4-fix @22527f4`, `feat/reminder-pref @68e9dd0` (merged), `fix/decodejson-ioeof-strict @f41fa9c3`, `wip/pr-review98-recovered @a4f3bf2`, `feat/reporting-streaming @d04c24fb`.

---

## 7. Engineering capability inventory (reusable, lintas project)

| Kapabilitas | Lokasi source | Baris | Acceptance | Fungsi |
|---|---|---|---|---|
| Branch-aware dispatch | `~/.hermes/scripts/branch_preflight.py` | 406 | `branch_preflight_acceptance.sh` → **PASS=14** | base corrective = head PR branch, lock per branch, postflight (stale/deleted/revert/out-of-scope), recovery merge tanpa force |
| Resource lifecycle | `~/.hermes/scripts/resource_lifecycle.py` | 468 | `resource_lifecycle_acceptance.sh` → **PASS=28** | registry per task (worktree/cache/owner/size/eligibility/evidence), cleanup tanpa force, preflight disk, resume-check |
| Disk monitor (no-LLM) | `~/.hermes/scripts/resource_disk_monitor.py` (+ `.sh` wrapper) | 157 | `resource_disk_monitor_acceptance.sh` → **PASS=23** | health status sebagai data (bukan exit code), anti-spam transisi, state atomic, cron `a96fcf072877` |
| Executor failover | `~/.hermes/scripts/executor_failover.py` | 341 | `selftest` PASS | ladder claude→codex→hermes, reset time persisten, probe cache |
| Worker dispatcher | `~/.hermes/scripts/worker_dispatch.sh` | 449 | dipakai produksi (60+ run) | slot paralel, freeze guard, resource gate, feedback persisten, auto-chain, checkpoint |
| Coordinator state | `~/.hermes/projects/absen-kilat/coord.py` | 994 | dipakai produksi | backlog status machine, report dedup by run-id+signature, tick-id, sync-actions, heartbeat |
| Worktree adoption | `~/.hermes/scripts/adopt_worktrees.py` | 61 | dipakai (21 worktree) | adopsi workspace lama ke registry tanpa menghapus apa pun |

Semua tanpa dependency eksternal, nol biaya API tambahan, dan acceptance-nya deterministik (tanpa LLM).

---

## 8. Freeze readiness checklist

| # | Kriteria | Status | Bukti |
|---|---|---|---|
| 1 | main stabil & CI PASS | **PASS** | §1 |
| 2 | Full regression hijau | **PASS** | 6/6 paket `ok` |
| 3 | Migrasi konsisten | **PASS** | 22 berkas, versi unik, diterapkan tes DB |
| 4 | Tidak ada blocker keamanan terbuka | **PASS** | #104 review PASS (menunggu approval, bukan defect terbuka) |
| 5 | Worker/workspace direkonsiliasi | **PASS** | §6 |
| 6 | Persistent state konsisten | **PASS** | §6 |
| 7 | Disk protection aktif | **PASS** | monitor 3 tick `completed`, acceptance PASS=23 |
| 8 | Workspace lifecycle teruji | **PASS** | acceptance PASS=28, orphans eligible = 0 |
| 9 | Branch-aware dispatch teruji | **PASS** | acceptance PASS=14 |
| 10 | Freeze guard menegakkan hold | **PASS** | dispatch item non-allowlist → exit 23 |
| 11 | Deployment | **N/A** | tidak ada deploy |
| 12 | Checkpoint #98/#99 terdokumentasi | **PASS** | komentar PR + `checkpoint-98.md`, `checkpoint-99.md` |

---

## 9. Resume procedure

### 9.1 Membuka freeze
```bash
rm ~/.hermes/projects/absen-kilat/FREEZE     # atau longgarkan allowlist di berkas itu
```

### 9.2 Melanjutkan corrective (branch-aware)
```bash
~/.hermes/scripts/worker_dispatch.sh --project absen-kilat --repo /home/ubuntu/absen-kilat \
  --item pr-review:98 --target-branch feat/shift-s6-today --mode corrective \
  --max-parallel 2 --test-cmd 'cd backend && go vet ./... && go test ./...'
```

### 9.3 Melalui engineering-platform (target berikutnya)
Setelah MVP platform ada, alur resume menjadi:
1. **Extract** — kemampuan §7 diangkat menjadi modul platform (dispatch, lifecycle, monitor, failover, coordinator) dengan kontrak yang sama dan acceptance yang sama.
2. **Validate** — AbsenKilat sebagai **pilot consumer**: jalankan acceptance suite yang sama dari platform (bukan dari `~/.hermes/scripts`), bandingkan hasil (`PASS=14/28/23` harus identik).
3. **Reuse** — project lain memakai modul platform; `~/.hermes/scripts/*` menjadi thin wrapper/deprecated setelah paritas terbukti.

Perintah platform yang direncanakan (belum diimplementasikan): `platform dispatch --project ... --target-branch ... --mode corrective`, `platform resource scan|clean|evidence`, `platform monitor disk`, `platform executor select|record`.

---

## 10. Riwayat merge & perubahan SHA

| SHA | Isi |
|---|---|
| `c91fc71` | baseline saat freeze dimulai (setelah #103) |
| `89cd478` / `b32ba6c` | dokumen baseline v1 + addendum rekonsiliasi (#105, #106) |
| `7f393584` | **#102 merged** (reminder E1) |
| **`84cf620`** | **#96 merged** (S4 corrective, review PASS putaran 6) — **baseline final dokumen ini**; post-merge: `go vet` 0, `go test ./...` 6/6 paket `ok`, 22 migrasi, CI main `success` |
| _menyusul setelah approval_ | `#104` (security, head `f41fa9c3`) → SHA baru + post-merge regression evidence ditambahkan di sini |

**Catatan:** dokumen ini tidak mengklaim #96/#104 merged sampai bukti post-merge tersedia. Setiap perubahan SHA wajib disertai hasil `go vet` + `go test ./...` pada SHA tersebut.
