# AF-01 — architecture baseline (ADR/SDD), module ownership, import rules, transaction contracts

Status: design baseline for review. Planning only — no refactor, no code change, no migration in this document. Builds on [`architecture-foundation-af-00-audit.md`](architecture-foundation-af-00-audit.md). Baseline revision: `origin/main` @ `556debca35ef8933a33ea0ccb4649f7e0131c0d7`.

## 1. Decision (ADR form)

**Context.** Issue #109 asks for a Go modular monolith with explicit domain ownership, no circular imports, no cross-module writes, and documented cross-module reads/transactions, without a big-bang refactor. The current backend (`backend/internal/{domain,repo,service,transport}`) is one flat Go module: every domain's types, persistence and handlers live in the same four packages, selected only by filename convention (`shift_*.go`, `leave_*.go`, …). There is no package boundary and no enforced ownership today (AF-00 §2 "Module and dependency boundaries": PARTIAL).

**Decision.** Adopt ownership *by convention and CI check* before any physical package move. AF-01 defines the module map and import rules below and ships only: (a) this document, (b) a repository-only import-boundary check (candidate: `go vet`-style static check or a small custom linter run in CI, scoped to `backend/internal/**`) that fails if a future change violates the rules, (c) no change to existing package paths, symbols, or SQL. Physical extraction into per-module subpackages (`internal/modules/<name>/{domain,application,ports,infrastructure,transport}` as sketched in issue #109) is a separate, later, opt-in slice per module — not part of AF-01's acceptance.

**Rationale.** The constitution (`docs/reengineering/engineering/CONSTITUTION.md`) requires preserving observed behavior and minimal changes; the Independent Change Strategy directive (issue #109 comment `7311927252`) requires every slice to be independently buildable/testable/mergeable. A file-move-only refactor across ~40 service/repo files touches every module at once and is neither independently reviewable nor low-risk. Declaring ownership and enforcing it going forward gets the CI boundary test (issue #109's AF-01 acceptance) without a big-bang rewrite, and gives each later physical-extraction slice (one module at a time) a contract to converge on.

**Status.** Proposed — needs owner review before a child issue is opened (see decision digest).

## 2. Module ownership map (by current file convention, not yet by package)

| Module (logical) | Owns (today's files) | Exposed read contract (today) | Notes |
|---|---|---|---|
| **identity** | `service/auth_*.go`, `service/access_service.go`, `repo/user_repo.go`, `repo/refresh_token_repo.go`, `repo/auth_rate_limit_repo.go`, `repo/email_verification_repo.go`, `authz/registry.go`, `transport/auth_handler.go`, `transport/access_handler.go`, `transport/middleware_auth.go`, `transport/middleware_permission.go` | authenticated principal, role, effective permissions (`/me`, `/me/permissions`) | Security-sensitive; no behavior change without owner approval per AUTONOMY_POLICY §2.3. |
| **employee/profile** | `service/profile_service.go`, `transport/profile_handler.go` | employee profile lookup | Thin today; may fold into identity or stay separate — open question, see digest. |
| **shift** | `service/shift_*.go` (via `attendance_shift_*` naming overlap, see below), `repo/shift_repo.go`, `repo/shift_seed_test.go`, `transport/shift_handler.go`, `transport/shift_today.go`, `transport/roster_handler.go`, `domain/shift.go` | effective shift / roster query | `attendance_shift_test.go`, `attendance_shift_db_test.go`, `attendance_workwindow_test.go` live under `service/` with `attendance_` prefix but test shift+work-window behavior consumed by attendance — cross-module test, not cross-module write. |
| **attendance** | `service/attendance_service.go`, `service/geocode_service.go`, `service/geofence.go`, `service/checkpoint_service.go`, `service/qr_service.go` (qr_service file not yet listed but referenced by `qr_handler.go`/`repo/qr_token_repo.go`), `repo/attendance_repo.go`, `repo/checkpoint_repo.go`, `repo/qr_token_repo.go`, `domain/checkpoint.go`, `transport/attendance_handler.go`, `transport/checkpoint_handler.go`, `transport/qr_handler.go`, `transport/geocode_handler.go`, `transport/team_attendance_handler.go` | check-in/out, QR checkpoint, evidence state | Consumes `employee` + `shift` read contracts. Highest-risk module (money/attendance-adjacent; correctness-critical). |
| **leave** | `service/leave_service.go`, `repo/leave_repo.go`, `transport/leave_handler.go` | leave requests/balance | |
| **overtime** | `service/overtime_service.go`, `repo/overtime_repo.go`, `transport/overtime_handler.go`, `domain/overtime.go` | overtime requests | |
| **project/partner** | `service/project_service.go` (via repo), `repo/project_repo.go`, `transport/project_handler.go`, `domain/project.go` | project/partner lookup | |
| **reporting** | `service/employee_report.go`, `repo/report_repo.go`, `transport/report_handler.go`, `transport/reports_export_test.go` | read-only projections, CSV/XLSX export | Must stay read-only against other modules' tables; no writes. |
| **notification** | `service/notification_service.go`, `repo/notification_repo.go`, `repo/notification_preference_repo.go`, `transport/notification_handler.go` | user notification preferences/delivery | |
| **banner** | `domain/banner.go`, `repo/banner_repo.go`, `transport/banner_handler.go` | active banner read | Added after AF-00's audited SHA; small, low-risk. |
| **platform/settings** (candidate `platform` per issue #109's target tree) | `repo/settings_repo.go`, `repo/location_repo.go`, `transport/appinfo_handler.go` | generic key/value settings, work-window/location config | Today generic DB settings double as config; **not** a feature-flag/entitlement model (AF-00 §2 "Flags, entitlements, branding": PARTIAL/NOT PRESENT). AF-02 builds the real model on top of or beside this. |

`backend/internal/domain/models.go` currently holds shared types used across modules (e.g. attendance/shift/user structs) — this is the one package that legitimately stays shared per issue #109's `shared/` convention ("small stable primitives only"); it must not grow module-specific business rules.

## 3. Import rules (target, enforced incrementally)

1. `domain` types for module X may be read by any module, but only module X's `service`/`repo` files may **write** them (no cross-module repo calls that mutate another module's tables).
2. `transport/*_handler.go` for module X may only call `service` functions whose file prefix matches X (or the shared `middleware_*`/`clientip`/`paginate`/`decodejson` helpers, which are infrastructure, not a business module).
3. Cross-module **reads** (e.g. attendance reading shift, reporting reading attendance+leave+overtime) are allowed and already happen; each must be traceable to one of the "owns" rows above. Any cross-module **transaction** (a single DB transaction touching two modules' tables) must be named and justified in this document before it is added — none is currently known to exist beyond migration-time schema (all 25 migrations run in one sequential transaction chain per `backend/internal/db/db.go`, which is infrastructure, not business-module coupling).
4. No module may import another module's `_test.go` helpers; shared test fixtures belong in a `testutil`-style helper, not an ad hoc cross-module import (none found today, so this is a forward rule, not a current violation).
5. No circular ownership: `identity` is depended on by every other module (it exposes principal/permissions) and depends on none of them.

## 4. CI boundary test plan (AF-01 acceptance item)

- **Mechanism**: a Go test (e.g. `backend/tests/architecture/import_boundary_test.go`, matching the `tests/architecture/` path already proposed in issue #109's target tree) that walks `go list -deps` or parses imports per file-prefix group and fails on a violation of rule 1/2/5 above.
- **Scope for AF-01**: enforce rules against the **current flat package layout** using the file-prefix convention in §2 (not package paths, since no physical move happens in AF-01). This is intentionally weaker than a real package-boundary check — it catches accidental new cross-module writes by filename heuristic, not by compiler-enforced visibility. Upgrading to compiler-enforced boundaries happens only when a module is physically extracted (future, per-module slice).
- **Risk if skipped**: none of today's ~40 service/repo files have an ownership contract; a future PR could add a cross-module write with no test to catch it. This is the concrete gap AF-01 exists to close.
- Runs in the existing `backend` CI job (`.github/workflows/ci.yml`) alongside `go build`/`go test`; adding it is additive (new test file), not a CI config rewrite.

## 5. Transaction contracts

- No application-level cross-module DB transaction was found in the AF-00 audit or this baseline's spot check. Each module's service functions open and commit their own transaction scoped to their own tables (standard Go `sql.Tx` per request, per existing convention in `repo/*.go`).
- Attendance's dependency on shift and employee data is **read-then-write**, not a joint transaction: attendance reads the effective shift/employee row, then writes its own `attendance` row in its own transaction. This must be preserved — do not introduce a shared transaction spanning attendance+shift tables without a documented reason and migration/rollback plan, per issue #109 §B ("Cross-module writes prohibited; cross-module reads and atomic transactions require documented ownership and rationale").
- If AF-06 (attendance correctness/idempotency) later needs a stronger guarantee (e.g. a unique constraint spanning attendance+checkpoint), that is AF-06's migration to propose and justify, not AF-01's.

## 6. Acceptance criteria for AF-01 (child-issue-ready)

1. This document merged to `docs/reengineering/design/` (no code change).
2. One new CI-run test enforcing §3 rules 1/2/5 by file-prefix heuristic, with a passing run against current `main` (no existing violation) and a failing fixture test (red/green) proving the check actually catches a violation.
3. No change to `backend/internal/{domain,repo,service,transport}` file locations, package names, or exported symbols.
4. No change to any `.sql` migration.

## 7. Risks / explicitly deferred

- File-prefix heuristic is weaker than package-enforced boundaries and can be gamed by inconsistent naming (e.g. the `attendance_shift_*` files already straddle attendance/shift). AF-01's check should flag these as a named, documented exception, not silently pass them.
- Physical extraction into `internal/modules/<name>/...` (issue #109's full target tree) is explicitly **not** AF-01's acceptance; it is future work, one module at a time, each its own independently mergeable slice per the Independent Change Strategy directive.
