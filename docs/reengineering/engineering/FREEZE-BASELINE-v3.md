# HRMS Engineering Baseline v3 — FINAL (AbsenKilat code freeze)

**Tanggal:** 2026-11-30 (UTC)
**Repo:** `sanusiharun/absen-kilat`
**Baseline main SHA:** `59d47d9e1ff6b3159c5cf18317345f1b2f3e875b`
**Freeze:** `state=active` (transisi hanya lewat otorisasi owner — lihat §9.1)
**Deployment:** TIDAK ada · **Billing tambahan:** TIDAK ada · **Credit Scoring:** TIDAK dimulai
**Status validasi:** ChatGPT **CONDITIONAL PASS** pada v2; seluruh catatan sudah dikoreksi di v3 ini (§11).

---

## 1. Verifikasi teknis pada SHA baseline

Dijalankan pada worktree bersih di `origin/main` (`/tmp/wt-main`, detached pada SHA di atas):

| Verifikasi | Perintah | Hasil |
|---|---|---|
| Static analysis | `go vet ./...` | exit 0 |
| Full regression | `TMPDIR=/dev/shm go test ./...` | **6/6 paket `ok`** (authz, config, db, repo, service, transport) |
| Migrasi (jumlah + duplikat) | `ls backend/internal/db/migrations/*.sql` | **22 berkas**, versi `001`–`022`, **0 duplikat** |
| Migrasi (penerapan nyata) | bagian dari `go test ./internal/db/` | semua migrasi diterapkan berurutan pada DB uji |
| CI main | GitHub Actions pada `59d47d9e` | **CI = success**, **SDD foundation = success** |

**Post-merge evidence per PR yang masuk fase freeze:**

| PR | Head | Merge commit | Review akhir | Bukti post-merge |
|---|---|---|---|---|
| #102 (reminder E1) | `68e9dd0` | `7f393584` | PASS, 0 temuan | vet 0 · 6/6 ok · 22 migrasi · CI success |
| #96 (S4 corrective) | `ed147d3` | `84cf6201` | PASS putaran 6 (1 minor diperbaiki) | vet 0 · 6/6 ok · 22 migrasi · CI success |
| #104 (security hardening) | `f41fa9c3` | `59d47d9e` | PASS putaran 3 (1 minor diperbaiki) | vet 0 · 6/6 ok · 22 migrasi · **CI success** |

Evidence files: `~/.hermes/evidence/absen-kilat/{issue-39-post-merge,issue-64-post-merge}.json`.

---

## 2. Product completion status per module

| Module | Cakupan | Status | Bukti |
|---|---|---|---|
| **Absensi inti** | check-in/out, today, riwayat, geofence, QR, device | **SELESAI** | #56–#59, tes repo/transport |
| **Shift 24/7 S1–S5** | migrasi+domain, service/repo/CRUD, telat & early-leave, sesi lintas tengah malam, roster + UI admin | **SELESAI** | #61, #62, #63, **#64**, #65 closed; PR #86–#98 |
| — **S6** `/my/shift/today` | endpoint + kartu mobile | **CHECKPOINT** | #98, branch `feat/shift-s6-today @314444c4` |
| — **S7** lembur–checkpoint | kaitan shift ↔ lembur ↔ checkpoint | **BELUM** (aturan bisnis belum diputuskan) | #67, worktree 3 commit |
| **Akses menu M1–M9** | registry, migrasi, resolver+middleware, `/me/permissions`, UI checkbox, matriks aksi, akses efektif, guard owner, design doc | **SELESAI** | #44–#52 closed |
| — **M10** | role kustom + scope data | **BACKLOG P2** | #53 |
| **Reporting D1–D4** | CSV harian/per pegawai, XLSX (tanpa dependency baru), tombol export UI | **SELESAI** kecuali D3 | #35, #36, #38 closed (PR #100/#101) |
| — **D3** | dokumen kontrak kolom export | **FREEZE PARKED** | #37 |
| **Reminder E1** | preferensi backend: aktif/nonaktif + jam (`08:45`) + zona IANA, PATCH atomik | **SELESAI** | **#39 closed (PR #102)** |
| — **E2–E4** | toggle mobile, local notification, penyatuan #12 | **BELUM** | #40, #41 |
| **Security hardening** | strict JSON decode: tolak trailing JSON/garbage/duplikat, body opsional hanya kosong | **SELESAI** | **PR #104 merged `59d47d9e`** |
| **Checkpoint/regularisasi B1–B6** | migrasi, service, endpoint, approval, layar mobile, antrean admin | **BELUM** | #27–#32 |
| **Tim/manager C1–C2** | GET absensi tim, halaman "Tim Saya" | **BELUM** | #33–#34 |
| **Jendela absensi A1–A3** | mode off/mark/block, grace, halaman pengaturan | **BELUM** | #25–#26 |
| **Engineering capabilities** | dispatch branch-aware, resource lifecycle, disk monitor, executor failover, coordinator, freeze control | **SELESAI + acceptance** | §7 |

---

## 3. Remaining backlog (rekonsiliasi: 13 `done`, 16 `blocked`, **0** `pending/running/review`)

### 3.1 Keputusan owner (5)
| Item | Keputusan yang diminta |
|---|---|
| `task:roster-overlap-rule` | terima/tolak overlap penugasan |
| `task:early-leave-grace-decision` | grace pulang cepat 0/15 menit/per lokasi |
| `task:identity-c3-provenance` | provenance login (security) — sekarang / versi admin / tunda |
| `task:stale-open-session-policy` | sesi terbuka basi: bertanda / tutup `end+2j` / tutup 24 jam |
| `task:admin-role-gate-supervisor` | akses supervisor ke `/admin/*` |

### 3.2 Checkpoint (5 item, 2 PR)
| Item | Isi |
|---|---|
| `issue:66` + `pr-review:98` + `pr98-shift-today-error-path` | **#98** S6 — penanda `needs_action` + tes; kerja pemulihan `wip/pr-review98-recovered @a4f3bf2` |
| `task:reporting-streaming` + `pr99-rebase` | **#99** streaming — konflik #101 di `admin_handler.go`, keyset pagination, tes ScopeTeam |

### 3.3 Freeze-parked (6)
`issue:37` (D3 docs) · `issue:40` (E2 mobile) · `issue:53` (M10 role kustom) · `issue:67` (S7 lembur) · `task:attendance-shift-id-populate` · `shift-today-employee-permission`

---

## 4. Acceptance gap & known defects / technical debt

| # | Item | Sifat | Detail |
|---|---|---|---|
| 1 | #98 (S6) | acceptance gap | Penanda `needs_action` saat sesi anchor melewati `windowEnd` belum ada; tes penanda belum ada |
| 2 | #99 (streaming) | defect + konflik | `OFFSET` pagination pada data berubah (baris bisa terlewat/duplikat); konflik dengan jalur XLSX #101 |
| 3 | S7 lembur | tech debt | `shift_overtime.go` versi awal dead code; perbaikan di worktree tanpa PR; aturan pembulatan lembur belum diputuskan |
| 4 | `early_leave` | tech debt | masih flag turunan; jadi kolom status butuh migrasi pelebaran `CHECK` |
| 5 | Supervisor `/admin/*` | defect RBAC | `RequireRole(super_admin,hr)` → supervisor 403 sebelum handler; ScopeTeam tak terpakai di UI admin |
| 6 | `wip/pr-review98-recovered` | tech debt | 4 commit divergen (4 ahead / 6 behind) dari branch PR #98 |
| 7 | `CUTOFF_HOUR` legacy | tech debt | fallback lama saat tanpa penugasan shift — sengaja dipertahankan (aturan sesi §6), jangan dihapus tanpa migrasi data |

---

## 5. Outstanding owner decisions

1. Lima keputusan aturan bisnis/RBAC di §3.1.
2. **Final freeze approval** (setelah validasi ChatGPT atas dokumen ini).
3. Keputusan arah: mulai engineering-platform MVP setelah freeze final disetujui.

Sudah diputuskan & mengikat: `windowEnd` keras (PR #103) · AUTONOMY_POLICY §8/§9 · BOOST MODE (tick 5 mnt, laporan 2 jam) · executor ladder claude→codex→hermes · branch-aware dispatch · resource lifecycle · development freeze · **approval merge #104 @ f41fa9c3** (dilaksanakan).

---

## 6. Residual security risk (termasuk identity C3)

| Risiko | Status | Dampak | Mitigasi sekarang | Sisa pekerjaan |
|---|---|---|---|---|
| **C3 identity provenance** | **TERBUKA (diterima sementara)** | Sesi menyimpan user + credential version, tetapi bukan provenance eksplisit (device/IP/metode) → audit login C3 belum lengkap | Validasi sesi + `credential_version` tetap berlaku; rate limit auth aktif (migrasi 017) | `task:identity-c3-provenance` — butuh approval owner (security-sensitive), migrasi + audit trail |
| Token/secret di riwayat | TERBUKA (diketahui) | Token mati (`JOB_API_TOKEN`) masih ada di histori git + execution lama | Token tidak dipakai lagi | Rotasi + pembersihan histori (butuh approval, di luar freeze) |
| Strict JSON decode | **DITUTUP** | Body trailing/duplikat/garbage pernah diterima | PR #104 merged: semua jalur request-body memakai `decodeJSON`; body opsional hanya menoleransi body kosong | — (tes handler menutup leave/admin/roster) |
| RBAC supervisor | TERBUKA (defect) | Supervisor 403 di `/admin/*` → ScopeTeam tidak terpakai di UI | Backend ScopeTeam berfungsi pada jalur API yang mengizinkan | Keputusan §3.1 (`admin-role-gate-supervisor`) |
| Dependency/secret baru | AMAN | — | Fase freeze: 0 dependency baru, 0 credential baru, 0 biaya | — |

---

## 7. Worker & workspace reconciliation

- **Worker aktif: 0.** Run terakhir `20261130T044746Z-issue64` (exit 0); tidak ada item `running` di backlog.
- **Worktree: 12** tersisa; 9 dibersihkan setelah evidence (1.5 GB → 45 MB) karena branch sudah di main & tidak dipakai PR terbuka.
- **Dilindungi:** worktree dengan uncommitted changes, commit belum di-push, atau head dipakai PR terbuka (`issue64`, `issue66`, `pr-review98`, `pr-review102`, `decodejson-ioeof-strict`, `issue39`, `issue53`, `issue67`, `taskreporting-streaming`, `pr98-shift-today-error-path`, `taskattendance-shift-id-populate`, `issue37`).
- **Semua kerja relevan ter-push:** `feat/reminder-pref @68e9dd0` (merged), `feat/shift-s4-fix @ed147d3` (merged `84cf6201`), `fix/decodejson-ioeof-strict @f41fa9c3` (merged `59d47d9e`), `wip/pr-review98-recovered @a4f3bf2`, `feat/reporting-streaming @d04c24fb`.
- **Persistent state:** `coordinator.db` (backlog), `resource_state.db` (registry resource), `~/.hermes/preflight/records` (base SHA), `~/.hermes/evidence/absen-kilat/` (evidence), `reports_sent.jsonl` (dedup laporan), `FREEZE.audit.jsonl` (audit transisi freeze).

---

## 8. Engineering capability inventory (reusable, lintas project)

| Kapabilitas | Lokasi source | Baris | Acceptance | Fungsi |
|---|---|---|---|---|
| Branch-aware dispatch | `~/.hermes/scripts/branch_preflight.py` | 406 | `branch_preflight_acceptance.sh` → **PASS=14** | base corrective = head branch PR; lock per branch; postflight (stale/deleted/revert/out-of-scope); recovery merge tanpa force |
| Resource lifecycle | `~/.hermes/scripts/resource_lifecycle.py` | 468 | `resource_lifecycle_acceptance.sh` → **PASS=28** | registry per task (worktree/cache/owner/size/eligibility/evidence), cleanup tanpa force, preflight disk, resume-check |
| Disk monitor (no-LLM) | `~/.hermes/scripts/resource_disk_monitor.py` (+`.sh`) | 157 | `resource_disk_monitor_acceptance.sh` → **PASS=23** | health sebagai data (bukan exit code), anti-spam transisi, state atomic, 3 tick cron `completed` |
| Executor failover | `~/.hermes/scripts/executor_failover.py` | 341 | selftest PASS | ladder claude→codex→hermes, reset time persisten |
| Worker dispatcher | `~/.hermes/scripts/worker_dispatch.sh` | 449 | produksi (70+ run) | slot paralel, freeze guard (state-aware), resource gate, feedback persisten, auto-chain |
| Coordinator state | `~/.hermes/projects/absen-kilat/coord.py` | 994 | produksi | backlog state machine, report dedup run-id+signature, tick-id, sync-actions, heartbeat |
| Worktree adopter | `~/.hermes/scripts/adopt_worktrees.py` | 61 | dipakai (21 worktree) | adopsi workspace lama ke registry tanpa menghapus apa pun |
| **Freeze control** | `~/.hermes/scripts/freeze_control.py` | 148 | uji langsung (§9.1) | transisi freeze terotorisasi + audit append-only; menolak `rm`-style & wildcard |

---

## 9. Resume procedure

### 9.1 Membuka freeze — HANYA melalui transisi terotorisasi owner

**DILARANG:** `rm FREEZE`, mengedit `state` manual, atau allowlist wildcard `*` (mekanisme menolaknya).

```bash
# 1) lihat state & audit
python3 ~/.hermes/scripts/freeze_control.py status
python3 ~/.hermes/scripts/freeze_control.py audit

# 2) transisi (owner_approval WAJIB berupa referensi keputusan owner, scope WAJIB)
python3 ~/.hermes/scripts/freeze_control.py transition \
  --to resumed \
  --owner-approval "APPROVE-FREEZE-RESUME 2026-12-0X (owner)" \
  --scope "engineering-platform MVP saja; fitur bisnis AbsenKilat tetap beku"

# 3) kembali ke beku bila perlu
python3 ~/.hermes/scripts/freeze_control.py transition --to active \
  --owner-approval "FREEZE-RESTORED 2026-12-0X (owner)" --scope "kembali beku"

# 4) izin pekerjaan spesifik (bukan wildcard)
python3 ~/.hermes/scripts/freeze_control.py allow --item issue:66 \
  --owner-approval "APPROVE-ITEM-66 2026-12-0X (owner)"
```

Guard `worker_dispatch.sh` menegakkan **state**, bukan keberadaan berkas. Bukti uji: transisi tanpa `--owner-approval` → **rc 3**; wildcard → **rc 4**; transisi terotorisasi → dispatch non-allowlist diizinkan; kembali `active` → diblokir lagi; dua transisi tercatat di `FREEZE.audit.jsonl`.

### 9.2 Melanjutkan corrective (branch-aware)
```bash
~/.hermes/scripts/worker_dispatch.sh --project absen-kilat --repo /home/ubuntu/absen-kilat \
  --item pr-review:98 --target-branch feat/shift-s6-today --mode corrective \
  --max-parallel 2 --test-cmd 'cd backend && go vet ./... && go test ./...'
```

### 9.3 Melalui engineering-platform (target berikutnya)
1. **Extract** — kapabilitas §8 diangkat jadi modul platform dengan kontrak & acceptance yang sama.
2. **Validate** — AbsenKilat sebagai pilot consumer; acceptance dijalankan dari platform dan hasilnya harus identik (**14 / 28 / 23 PASS**).
3. **Reuse** — project lain memakai modul platform; `~/.hermes/scripts/*` menjadi wrapper tipis/deprecated setelah paritas terbukti.

Rencana perintah platform (belum diimplementasikan): `platform dispatch --mode corrective`, `platform resource scan|clean|evidence`, `platform monitor disk`, `platform executor select|record`, `platform freeze transition`.

---

## 10. Freeze readiness checklist

| # | Kriteria | Status | Bukti |
|---|---|---|---|
| 1 | main stabil & CI PASS | **PASS** | §1 (CI success @ `59d47d9e`) |
| 2 | Full regression hijau | **PASS** | 6/6 paket `ok` |
| 3 | Migrasi konsisten & tervalidasi | **PASS** | 22 berkas, 0 duplikat, diterapkan tes DB |
| 4 | Tidak ada blocker keamanan terbuka | **PASS** | #104 merged; risiko residual didokumentasikan §6 |
| 5 | Worker/workspace direkonsiliasi | **PASS** | 0 worker, 12 worktree, semua commit ter-push |
| 6 | Persistent state konsisten | **PASS** | backlog 13 done / 16 blocked / 0 pending-running-review |
| 7 | Disk protection aktif | **PASS** | monitor 3 tick `completed`, acceptance 23 |
| 8 | Workspace lifecycle teruji | **PASS** | acceptance 28, orphan eligible = 0 |
| 9 | Branch-aware dispatch teruji | **PASS** | acceptance 14 |
| 10 | Freeze ditegakkan lewat otorisasi | **PASS** | §9.1 + audit log |
| 11 | Deployment | **N/A** | tidak ada deploy |
| 12 | Checkpoint #98/#99 terdokumentasi | **PASS** | komentar PR + `checkpoint-98.md`/`checkpoint-99.md` |

---

## 11. Koreksi atas catatan ChatGPT (v2 → v3)

| Catatan | Koreksi di v3 |
|---|---|
| §9.1 membuka freeze dengan `rm FREEZE`/wildcard allowlist | **Diganti** mekanisme `freeze_control.py` (transisi terotorisasi + audit, menolak `rm`/wildcard), guard state-aware, diuji langsung |
| Rekonsiliasi jumlah backlog | **14 → 13 done** (decodejson + pr102-strict-json) dan **16 blocked** terklasifikasi: 5 keputusan owner, 5 checkpoint, 6 freeze-parked; **0** pending/running/review |
| Residual security risk termasuk identity C3 | **Bagian §6 baru** (C3, token usang, strict JSON ditutup, RBAC supervisor, dependency) |
| Exact main SHA pasca #104 | **§1 + §12**: `59d47d9e1ff6b3159c5cf18317345f1b2f3e875b` dengan post-merge regression & migration validation |

---

## 12. Riwayat SHA (setiap SHA disertai bukti post-merge)

| SHA | Isi | Bukti post-merge |
|---|---|---|
| `c91fc71` | baseline awal freeze (setelah #103) | vet 0 · 6/6 ok |
| `89cd478` / `b32ba6c` | dokumen baseline v1 + addendum (#105, #106) | docs-only, CI success |
| `7f393584` | **#102 merged** (reminder E1) | vet 0 · 6/6 ok · 22 migrasi · CI success |
| `84cf6201` | **#96 merged** (S4 corrective) | vet 0 · 6/6 ok · 22 migrasi · CI success |
| **`59d47d9e`** | **#104 merged** (security hardening) → **baseline final** | vet 0 · 6/6 ok · 22 migrasi · **CI success** |

**Tidak ada klaim merge tanpa bukti.** #98/#99 tetap checkpoint dan tidak diklaim selesai.
