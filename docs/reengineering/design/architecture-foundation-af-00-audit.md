# AF-00 repository architecture gap audit

Status: read-only evidence report for issue #109 AF-00. This report does not approve implementation, release, migration, or changes to API, data, or RBAC.

## 1. Baseline and method

- Audited revision: `45f444d2c4d376f63921a71dab8d9a6ba936d02a` (`wt/absen-kilat/task109-af00-repository-audit`).
- Required comparison base: the same SHA.
- Repository limitation: neither the text of issue #109 nor a checked-in AF-01--AF-10 specification is present (`rg -n "AF-0[0-9]|AF-10|architecture foundation|issue #109|#109" docs openspec .github` returned no match). External GitHub access was expressly out of scope. Therefore the requested subject areas are audited below, but any exact mapping to AF-01--AF-10 and any issue-only decision is **UNKNOWN**.
- Status meanings: **VERIFIED** = directly established by current source/tests; **PARTIAL** = an implementation/evidence slice exists but the requested foundation capability is incomplete; **NOT PRESENT** = scoped repository search found no first-party implementation/evidence; **UNKNOWN** = cannot be determined from this checkout without issue-only, runtime, production, or device evidence.

Exact discovery commands (run from repository root unless prefixed):

```text
pwd
find .. -name AGENTS.md -print
sed -n '1,260p' AGENTS.md
sed -n '1,260p' docs/reengineering/INDEX.md
sed -n '1,300p' docs/reengineering/engineering/{CONSTITUTION,WORKFLOW,AGENT_PROTOCOL,VERIFICATION}.md
sed -n '1,320p' docs/reengineering/engineering/AUTONOMY_POLICY.md
sed -n '1,240p' admin/AGENTS.md
sed -n '1,240p' mobile/AGENTS.md
git status --short
git rev-parse HEAD
git branch --show-current
rg -n "AF-0[0-9]|AF-10|architecture foundation|issue #109|#109" docs openspec .github
rg --files -g '!**/node_modules/**'
find . -maxdepth 3 -type d | sort
find .github -maxdepth 3 -type f -print
find backend -maxdepth 2 -type f -print | sort
find mobile -maxdepth 3 -type f -print | sort
ls -1 backend/internal/db/migrations/*.sql | nl -ba
rg -n "foundation|entitlement|feature flag|branding|brand|PWA|restore|rollback|backup|migration|performance|latency|SLA|release" docs openspec backend admin mobile .github infra --glob '!**/node_modules/**' --glob '!**/package-lock.json'
rg -n "func Benchmark|testing.B|k6|load test|loadtest|autocannon|lighthouse|web-vitals|performance" backend admin mobile .github docs --glob '!**/node_modules/**'
rg -n "backup|restore|rollback|release|deploy|systemd|sqlite3|VACUUM INTO" . --glob '!**/node_modules/**' --glob '!**/package-lock.json' --glob '!*go.sum'
nl -ba <evidence-file> | sed -n '<cited-range>p'
```

The final command above was run for every cited file/range below. No network, GitHub, deployment, service, credential, or production-data command was run.

## 2. Gap matrix

| Area | Status | Repository evidence | Gap / boundary |
|---|---|---|---|
| AF roadmap traceability | **UNKNOWN** | No repository match for AF-00--AF-10 (command above). The reengineering index points to general workflow/design/features, not an AF roadmap (`docs/reengineering/INDEX.md:1-22`). | Exact AF number, approved target state, and issue-only unresolved decisions cannot be attributed from this checkout. They must be reconciled by the coordinator/owner without rewriting this audit by assumption. |
| Module and dependency boundaries | **PARTIAL** | The backend is one Go module (`backend/go.mod:1-13`) with composition in one entry point across repo/service/transport modules (`backend/cmd/api/main.go:61-162`) and layered conventions (`backend/README.md:5-30`). Admin and mobile are separate Node projects (`admin/package.json:1-28`; `mobile/package.json:1-38`). | Package layers exist, but business modules share one process, one database, one composition root, and concrete repositories. No checked-in architectural dependency test or module ownership contract was found. `backend/README.md:19` also points to the empty legacy `backend/migrations/`, while live migrations are under `internal/db/migrations`. |
| Database and migrations | **VERIFIED** for current mechanism; **PARTIAL** for lifecycle | SQLite uses WAL, foreign keys, 5 s busy timeout and one writer (`backend/internal/db/db.go:26-45`). Twenty-two embedded SQL migrations are sorted, tracked, transacted, and foreign-key checked (`backend/internal/db/db.go:23-24,60-153`); schema covers attendance (`backend/internal/db/migrations/001_init.sql:4-32`), RBAC/location/settings/approval (`006_rbac_locations.sql:6-66`), permission assignments/audit (`011_access_control.sql:1-43`), and shifts/roster (`018_shift.sql:1-38`). | Forward migration exists; no general rollback/down migration, preflight compatibility policy, backup, or restore procedure was found. Migration `018` explicitly relies on the ledger and is not independently repeatable (`018_shift.sql:1-4`). Single-writer SQLite capacity remains unquantified. |
| Authentication and RBAC | **VERIFIED** for enforcement; **PARTIAL** for foundation completeness | Access tokens are required and current role/active state is re-read from storage (`backend/internal/transport/middleware_auth.go:32-84`). Admin routes combine role and permission middleware (`backend/cmd/api/main.go:193-230`). Unknown admin permission mappings fail closed (`backend/internal/transport/middleware_permission.go:19-62`). Canonical menu/actions/scopes live in code (`backend/internal/authz/registry.go:44-75`) and assignments/audits in DB (`011_access_control.sql:3-43`). | Non-admin routes intentionally pass when no fine-grained route mapping exists (`middleware_permission.go:33-43`); whether AF requires entitlement checks beyond authentication is unknown. Existing identity review records unresolved atomic revocation and release-cutoff risks (`docs/reengineering/reviews/2026-11-28-identity-refresh-spec-impl-reconciliation.md:12-47`). Do not alter RBAC mappings or token policy from this audit. |
| Admin client | **PARTIAL** | Next.js 16/React 19 app with lint/build scripts (`admin/package.json:5-27`), same-origin API rewrites (`admin/next.config.ts:9-19`), token refresh/session handling (`admin/lib/api.ts:1-21,92-184`), and server-derived navigation (`admin/components/admin-shell.tsx:25-57,80-138`). Routes cover dashboard, attendance, reporting, users, access-adjacent UI, location, shift, roster, leave, overtime, projects, QR, device, and settings (`admin/app/**/page.tsx`). | No admin unit/E2E/accessibility test suite or PWA manifest/service worker was found. Local-storage bearer/refresh handling is observed behavior, not an approval to preserve that storage choice indefinitely. Hard-coded product branding remains (`admin/components/admin-shell.tsx:175-184`). |
| Employee client and parity | **PARTIAL** | Expo client calls auth/profile, attendance, today shift, location/settings, notifications, and leave APIs (`mobile/src/api/endpoints.ts:1-175`). Native camera/location permissions are declared (`mobile/app.json:11-52`). Attendance types retain approval/source/location fields (`mobile/src/api/endpoints.ts:19-37`). | Mobile has no test/typecheck script beyond Expo start targets (`mobile/package.json:32-37`), and CI does not exercise it. It does not expose all admin capabilities by design; the required parity definition is absent, so parity beyond employee flows is **UNKNOWN**. Camera/GPS behavior needs real-device evidence. |
| PWA / Expo state | **PARTIAL** | Expo SDK 54, Router 6, RN 0.81, secure store, camera, location and web dependencies are present (`mobile/package.json:5-30`); web favicon and native identifiers/permissions exist (`mobile/app.json:2-56`). | No EAS config, service worker, web manifest, offline attendance queue, or PWA acceptance evidence was found. `expo start --web` is a development script, not proof of an installable/offline PWA. Native build/signing/store-release state is **UNKNOWN**. |
| Flags, entitlements, branding | **PARTIAL** | Generic settings are DB key/value pairs (`backend/internal/db/migrations/006_rbac_locations.sql:33-44`; `backend/internal/repo/settings_repo.go:21-49`), and effective permissions act as access entitlements. Public/mobile settings expose work/photo behavior (`backend/internal/transport/appinfo_handler.go:20-44`; `mobile/src/api/endpoints.ts:46-52,124-131`). Branding is hard-coded in mobile config and native permission copy (`mobile/app.json:3-16,41-49`) and admin shell (`admin/components/admin-shell.tsx:175-184`). | No typed feature-flag registry, rollout/audience evaluation, subscription/plan entitlement model, tenant branding model, or branding asset pipeline was found. Generic settings and RBAC must not be relabeled as those capabilities without an approved contract. |
| CI and acceptance coverage | **PARTIAL** | CI builds/tests backend and installs/lints/builds admin (`.github/workflows/ci.yml:8-48`); SDD structure validation has its own workflow (`.github/workflows/sdd-foundation.yml:1-16`). Backend contains authz/config/DB/repo/service/transport tests, including DB-backed migration and attendance/roster tests. A detailed reporting acceptance plan exists (`docs/testing/pilot-slice-1-acceptance.md:15-65`). | CI omits `go vet`, `gofmt`, mobile install/typecheck/tests, browser/device flows, migration restore, performance, and execution of the documented shell acceptance plan. The plan itself says it is a plan rather than code (`pilot-slice-1-acceptance.md:1-4`). Current remote CI status was not queried. |
| Performance and capacity evidence | **NOT PRESENT** | Scoped search found no first-party Go benchmark, k6/load-test script, recorded Web Vitals/Lighthouse run, SLO, latency budget, or capacity result. SQLite settings are implementation choices only (`backend/internal/db/db.go:26-45`). The shift discovery explicitly calls for a future 500 x 90-day roster load test (`docs/reengineering/features/shift-scheduling.md:110-113`). | No production-readiness or scale claim is supported. Establish workloads, data volume, latency/error targets, and reproducible measurements before selecting architectural changes. |
| Release, migration, backup and restore practice | **PARTIAL** for start-up migration; **NOT PRESENT** for recoverability | API start applies pending migrations and fails on DB init error (`backend/cmd/api/main.go:42-52`). The repository has a minimal Caddy example (`infra/caddy/Caddyfile:1-10`) and policy forbids unapproved deployment (`docs/reengineering/engineering/AUTONOMY_POLICY.md:97-117`). | No versioned deployment manifest/pipeline, release checklist tied to app/schema compatibility, SQLite online-backup command, restore drill, RPO/RTO, or rollback runbook was found. `HANDOFF.md` contains historical systemd claims and paths outside the repository (`HANDOFF.md:47-99`), which are not current runtime evidence. |
| Documentation and repository-visible issue overlap | **PARTIAL**, with contradictions | Feature baselines and integrated backlog cover attendance, identity, shift, reporting, leave, etc. (`docs/reengineering/features/INDEX.md:1-3`; `docs/reengineering/backlog/INTEGRATED-BACKLOG.md:15-40`). Freeze v3 records 22 migrations and module status at an older SHA (`docs/reengineering/engineering/FREEZE-BASELINE-v3.md:1-22,36-49`). | Several discovery notes are stale: shift says no shift code/schema (`features/shift-scheduling.md:3-15`) although migration 018 and runtime wiring now exist; attendance still says no shift and lists earlier test gaps (`features/attendance.md:24-50`); dashboard notes no export (`features/dashboard-reporting.md:17-40`) although route permissions and export tests now exist. These are evidence snapshots, not current canonical requirements. Issue overlap outside checked-in references is **UNKNOWN**. |

## 3. Existing behavior to preserve during AF work

These are observed compatibility constraints, not newly approved business rules:

1. **Attendance contract and evidence.** Attendance persists check-in/out, `on_time|late`, photo/location and time (`backend/internal/db/migrations/001_init.sql:16-32`), later adding source, approval state, approver and location (`006_rbac_locations.sql:46-66`). Outside/field/missing-photo flows lead to pending while inside non-field with a photo is approved (`backend/internal/service/attendance_service.go:197-204`). Preserve response/error envelopes and endpoints unless an approved change explicitly migrates them (`backend/README.md:32-36`; `backend/cmd/api/main.go:187-231`).
2. **Shift-aware attendance with fallback.** Assigned shifts override the legacy cutoff; without an assignment the cutoff remains the fallback (`backend/internal/service/attendance_shift_test.go:73-116,165-206`). Early leave is derived while the stored status remains schema-compatible (`attendance_shift_test.go:118-163`). Cross-midnight sessions use explicit session ownership/date behavior (`backend/internal/service/attendance_service.go:264-327`). Any database or module split must preserve these invariants and their real-DB coverage.
3. **RBAC is enforced by the backend.** Role is read from storage so revocation is immediate (`backend/internal/transport/middleware_auth.go:65-84`); admin routes require role plus permission, unmapped admin routes are denied, and supervisor approval routes remain separately scoped (`backend/cmd/api/main.go:208-230`; `backend/internal/transport/middleware_permission.go:19-62`). UI menu visibility is not the security boundary.
4. **Client compatibility.** Admin relies on the `/api/v1` envelope, refresh flow, `/me`, and `/me/permissions` (`admin/lib/api.ts:92-193`; `admin/components/admin-shell.tsx:80-101`). Employee Expo relies on auth/profile/attendance/shift/settings/location/notification/leave shapes (`mobile/src/api/endpoints.ts:4-175`). AF tasks must either preserve both clients or carry an explicitly approved, versioned migration with parity tests.
5. **Data compatibility.** Migration ordering and `schema_migrations` names are persistent state (`backend/internal/db/db.go:60-98,126-151`). Existing roles, permission keys, scopes, attendance enums, source/approval enums, shift assignments, and audit rows cannot be renamed/backfilled/destructively rebuilt without separate approval and migration/restore evidence.

## 4. Risks and unresolved decisions

- **Roadmap authority:** exact AF-01--AF-10 requirements, dependencies, and issue #109 decisions are not repository-visible. This report must not be used to infer their acceptance or close them.
- **Database evolution/recovery:** decide the supported migration compatibility window, backup mechanism, restore verification, rollback/forward-fix policy, and RPO/RTO before structural DB work. SQLite single-writer capacity must be measured against an approved workload before considering a database replacement.
- **Security-sensitive boundaries:** decide whether foundation flags/entitlements are separate from RBAC/settings; how non-admin fine-grained authorization should work; and resolve the already documented identity token-revocation/cutoff gaps. All are owner-gated security changes, not audit conclusions.
- **Modularity:** decide the intended boundary (documented packages, enforced modular monolith, or deployable services) from measurable coupling/scale needs. Current shared database and composition root make a service split a data/API/security migration, not a folder-only task.
- **Client strategy:** decide whether “PWA” means the Expo web target, an installable offline web client, or the admin site; define required employee/admin parity and offline attendance semantics. Do not assume that offline writes, background location, or camera behavior are acceptable.
- **Brand/tenant model:** decide whether branding and entitlements are global, per organization, or per deployment, including authorization and cache invalidation. Current hard-coded branding and generic settings do not answer this.
- **Release evidence:** select staging/production ownership, artifact/version identity, schema compatibility checks, rollback/restore drills, and device/browser acceptance gates. Repository history and a health endpoint are insufficient production evidence.
- **Documentation authority:** reconcile stale discovery documents against the audited SHA while retaining history; do not silently turn old proposals or freeze claims into current requirements.

## 5. Candidate child tasks (not created or approved)

Small tasks are ordered by prerequisite and intentionally do not overlap:

1. **AF roadmap traceability record:** check in the owner-approved AF-01--AF-10 titles, scope, decisions, and source revision; map each requirement to evidence or `UNKNOWN` without changing application behavior.
2. **Architecture boundary contract:** document current Go/admin/mobile dependency directions and add a repository-only boundary check for prohibited imports; no runtime split.
3. **SQLite recovery proof:** write and exercise a synthetic-data backup/restore runbook against all 22 migrations, recording integrity/foreign-key checks and timings; no production data.
4. **CI parity gap:** add existing-tool checks for formatting/vet, mobile TypeScript, and repository validators; keep browser/device/performance jobs separate.
5. **Acceptance automation inventory:** convert one approved, current acceptance plan at a time into reproducible local/CI tests, beginning with auth/RBAC and attendance/shift invariants.
6. **Performance baseline:** define approved workloads and capture reproducible API, migration, roster/report, admin Web Vitals, and Expo startup measurements before any scaling redesign.
7. **Flags/entitlements/branding decision spec:** specify separate data, API, RBAC, caching, fallback, and migration contracts; implementation remains security/scope gated.
8. **Client/PWA decision and parity matrix:** define supported platforms, offline semantics, camera/GPS device checks, and admin/employee contract ownership before build/release work.
9. **Release compatibility checklist:** define artifact/schema versioning, preflight, forward-fix/rollback criteria, restore drill, and evidence ownership; no deployment action.
10. **Documentation reconciliation:** update only stale feature baselines after the approved AF source is available, preserving observed/inferred/desired/unknown labels and historical SHAs.

## 6. Audit verification

Commands were run from `backend/` unless stated otherwise. Every shell invocation also printed the environment warning `Failed to connect to bus: Operation not permitted`; it did not change the reported exit codes.

| Command | Exit | Observed result |
|---|---:|---|
| `gofmt -l .` | 0 | Reported eight pre-existing unformatted files: `internal/repo/leave_repo.go`, `internal/service/approval_policy_test.go`, `internal/service/geocode_service.go`, `internal/service/project_service_test.go`, `internal/service/qr_service.go`, `internal/transport/geocode_handler.go`, `internal/transport/leave_handler.go`, and `internal/transport/qr_handler.go`. They were not changed because this task permits only this report. |
| `go vet ./...` | 0 | No vet finding was emitted. |
| Initial worker `go test ./...` attempt (`stdout.log`) | 1 | `authz`, `config`, `db`, `repo`, and `transport` passed; packages without tests were reported accordingly. `internal/service` failed at `TestSMTP_RequiresStartTLS`: `listen tcp 127.0.0.1:0: socket: operation not permitted`. This sandbox-denied attempt did **not** pass. |
| Wrapper postflight `go vet ./... && go test ./...` (`verify.log`) | 0 | The separate postflight rerun completed successfully; the wrapper recorded `test_rc=0` and `postflight_rc=0`. This does not erase or reclassify the failed initial worker attempt above. |
| `git diff --check 45f444d2c4d376f63921a71dab8d9a6ba936d02a -- docs/reengineering/design/architecture-foundation-af-00-audit.md` (repository root) | 0 | No whitespace error was emitted for the corrected worktree diff against the exact base. A commit-bound rerun remains for the wrapper because this task explicitly forbids the worker from committing. |

No admin/mobile build, browser/device check, remote CI lookup, network test, deployment, or production-readiness test was run. The coordinator-requested evidence therefore contains both an initial environment-blocked test attempt and a successful wrapper postflight rerun, plus formatting debt; no production readiness is claimed.

## 7. Verification addendum (2026-12-06, re-checked against `origin/main` @ `556debca35ef8933a33ea0ccb4649f7e0131c0d7`)

This report was produced against an older checkout (`45f444d2...`, merge of PR #98) outside this repository, before issue #109's text was available to that worker. `origin/main` has since advanced through roughly 60 more commits, including PR #164 (batch2: fixes for issues #152, #154, #156, QR active-token filtering). A spot check against the current `origin/main` tip was run before reuse; conclusions below hold, with these deltas:

| Claim in §2 | Still true on `main`@`556debc`? | Delta |
|---|---|---|
| Module/dependency boundaries: one Go module, flat `internal/service` and `internal/repo`, no enforced ownership/import contract | **Yes, more pronounced** | `backend/internal/service/` and `backend/internal/repo/` each now hold ~35-40 files spanning auth, access, attendance, shift, leave, overtime, reporting, notification, project, banner, checkpoint — no subpackage split, no `module.go`, no boundary test. |
| Database: embedded, transacted, forward-only SQL migrations | **Yes** | Migration count is now **25**, not 22 (`024_work_window.sql`, `025_checkpoint.sql`, `023_banners.sql` added work-window and checkpoint/QR-approval and banner features after the audited SHA). No rollback/backup/restore mechanism added. |
| RBAC enforced server-side, fail-closed on unmapped admin routes | **Yes** | `middleware_auth.go` / `middleware_permission.go` paths unchanged in behavior; QR fix in PR #164 (`2f9f1a0`) scoped token issuance to active QR only — a bug fix inside the existing contract, not a boundary change. |
| CI omits `go vet`, `gofmt`, mobile install/typecheck/test | **Yes, unchanged** | `.github/workflows/ci.yml` on `main` still runs backend `go build`/`go test` and admin `lint`/`build` only; no `go vet`, no mobile job. |
| No feature-flag/entitlement/branding model; branding hard-coded | **Yes, unchanged** | No `featureflag`, `feature_flag`, `entitlement`, or `branding` identifier exists anywhere in `backend`, `admin`, `mobile`, or `docs` on `main`. `admin/components/admin-shell.tsx` still hard-codes the `AbsenKilat` display name and a fixed `absenkilat_role` storage key. |
| No PWA manifest/service worker; Expo web is a dev target only | **Yes, unchanged** | `mobile/package.json` still only exposes `expo start --web` / `expo export --platform web`; no manifest, no service worker, no EAS config. |

New surface not covered by the original audit because it postdates SHA `45f444d`: **banners** (`banner_handler.go`/`banner_repo.go`/`domain/banner.go`), **work window** (migration `024_work_window.sql`), and **checkpoint/QR approval** (`checkpoint_handler.go`/`checkpoint_service.go`/`checkpoint_repo.go`, migration `025_checkpoint.sql`). These are additional modules-by-convention that AF-01's ownership map (below) must account for; they do not change any §3/§4 conclusion, they extend the module list.

No additional command beyond read-only `git show`/`git ls-tree`/`git grep` against `origin/main` was run for this addendum. No application code, migration, or CI file was changed.
