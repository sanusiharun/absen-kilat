# AF-02..AF-10 — design summary

Status: design summary for review, one section per roadmap item from issue #109. Each section states goal, acceptance, dependencies, touched files/contracts, migration order, rollback, and whether it can run in parallel with sibling AF items — per the owner's Independent Change Strategy directive (issue #109 comment `7311927252`): every item below must be its own independently buildable/testable/mergeable slice. No implementation is authorized by this document; child issues are proposed separately (see issue #109 comment with the AF-01..AF-10 child-issue table).

Baseline: `origin/main` @ `556debca35ef8933a33ea0ccb4649f7e0131c0d7`. Builds on [AF-00 audit](architecture-foundation-af-00-audit.md) and [AF-01 baseline](architecture-foundation-af-01-baseline.md).

## AF-02 — flag/config/entitlement model

- **Goal.** A typed feature-flag/operational-control/entitlement model (issue #109 §C) distinct from today's generic `settings_repo.go` key/value store and from RBAC permissions. Default-off for unknown/new flags, audit log of changes, safe behavior under concurrent instances.
- **Acceptance.** New `feature_flags` + `feature_flag_audit_logs` tables (additive migration only); a `FeatureEvaluator` read contract (per issue #109's illustrative Go interface); tests for disabled/unknown flag, RBAC still enforced when a flag is on, and a simulated two-instance read-after-write check. No existing `settings_repo.go` caller changed.
- **Dependencies.** AF-01 (module ownership map must list `platform/featureflag` before code lands there).
- **Touched files/contracts.** New: `backend/internal/platform/featureflag/*` (or `backend/internal/service/featureflag_service.go` + `repo/feature_flag_repo.go` if AF-01's physical-module split hasn't happened yet — AF-02 should not block on AF-01's optional extraction). New migration `026_feature_flags.sql`. No existing handler/service file edited.
- **Migration order.** One additive migration, after `025_checkpoint.sql` (next free number at merge time — must rebase against `main` immediately before merge, per Independent Change Strategy "refresh baseline before merge").
- **Rollback.** Drop the two new tables; no existing table altered, so rollback has zero blast radius on current features.
- **Parallel/serial.** Can run **parallel** with AF-03/AF-04 once AF-01 merges (they depend on AF-01, not on each other) — issue #109 §J lists AF-01 → AF-02/03/04 as fan-out, not a chain between 02/03/04.

## AF-03 — versioned capability API and shared frontend provider

- **Goal.** `GET /api/v1/system/capabilities` (issue #109 §D) returning modules/features/permissions/maintenance/portals for the authenticated user, plus a shared frontend capability provider consumed by admin and mobile.
- **Acceptance.** New read-only endpoint, additive to existing `/api/v1/*` envelope; backend still denies unauthorized actions directly (UI gating is not the security boundary, per constitution item 3); refresh/old-client-compatibility test (old client ignoring new fields keeps working); contract test pinning the JSON shape.
- **Dependencies.** AF-02 (capabilities surface flag/entitlement state) for the `features`/`modules` fields; identity module (existing `/me/permissions`) for the `permissions` field — both are **reads**, no new write path.
- **Touched files/contracts.** New `backend/internal/transport/capabilities_handler.go` calling existing `authz` + new `featureflag` read contracts. New frontend package `packages/capabilities` (or equivalent within the existing admin/mobile structure — exact placement is an open decision, see digest) consumed additively; no existing admin page or mobile screen rewritten in this slice.
- **Migration order.** None (read-only composition of AF-02's tables + existing RBAC tables).
- **Rollback.** Remove the new endpoint and frontend package; no data migration to reverse.
- **Parallel/serial.** Depends on AF-02 merging first (needs the flag read contract); independently buildable once AF-02 lands. Can run parallel with AF-04.

## AF-04 — white-label design tokens, branding API and manifest

- **Goal.** Replace the hard-coded `AbsenKilat` branding in `admin/components/admin-shell.tsx` and mobile `app.json` with a per-installation branding source (issue #109 §K `white-label-distribution.md`), proven with two sample brands from one source tree — no customer forks.
- **Acceptance.** `system_branding` table (additive) + `GET /api/v1/system/branding` public endpoint serving only approved public assets/theme; two fixture brands rendering correctly in a test; no source-code branding string required for a brand change.
- **Dependencies.** AF-01 (ownership map), independent of AF-02/AF-03 at the data layer, but shares the same public-API surface convention as AF-03 — coordinate endpoint-path naming to avoid a later rename (declare both paths in the same PR description per Independent Change Strategy "declare touched shared contracts before dispatch").
- **Touched files/contracts.** New migration `027_system_branding.sql` (or next free number after AF-02's, whichever merges first — **serialize these two migrations' numbering**, do not dispatch both without checking the other's merged number first). New `backend/internal/transport/branding_handler.go`. Admin/mobile branding call sites changed only to *read* the new endpoint, not rewritten UI.
- **Rollback.** Fall back to the existing hard-coded constant if the endpoint is unreachable (explicit fallback-on-error, not silent); drop table to rollback data.
- **Parallel/serial.** Parallel with AF-02/AF-03 at the design level; **serial with AF-02 only on migration numbering** (shared file: the migrations directory), per Independent Change Strategy "serialize overlapping... shared files."

## AF-05 — admin web / employee PWA separation

- **Goal.** Install employee-facing PWA (manifest, scoped service worker under `/app/`, update UX) without turning admin into a PWA, while keeping Expo until parity is accepted (issue #109 §F).
- **Acceptance.** Manifest + scoped SW pass the browser smoke test on representative Android Chrome/iOS Safari; cache scope excludes admin/auth/API; existing attendance/shift/history functional parity preserved; no removal of Expo in this slice.
- **Dependencies.** AF-03 (capability gating for routes) and AF-04 (branding/manifest icons) should land first so the PWA manifest can consume real branding data instead of a placeholder — but AF-05 can start its shell/navigation work in parallel and only wire branding/capabilities at the end.
- **Touched files/contracts.** New `mobile/public/manifest.webmanifest` (or equivalent within existing Expo web output) and SW registration; no backend contract change beyond consuming AF-03/AF-04 reads.
- **Migration order.** None.
- **Rollback.** Unregister SW / remove manifest reference; no data to roll back.
- **Parallel/serial.** Largest item; should be **serial after** AF-03+AF-04 for the final integration, but its own internal UI/shell work can proceed in parallel branches that merge independently (small vertical slices per issue #109 §J).

## AF-06 — attendance correctness and peak readiness

- **Goal.** Idempotent check-in/out, atomic commit guarantees, concurrency/race tests, preserving existing shift semantics (AF-00 §3.2) — no duplicate or lost attendance.
- **Acceptance.** Idempotency key scoped to principal/operation/payload fingerprint; DB unique constraint preventing duplicate commits under concurrent replicas; race test proving it; existing `attendance_shift_test.go`/`attendance_shift_db_test.go` still pass unchanged.
- **Dependencies.** AF-01 (transaction-contract rules in §5 of the baseline doc govern what AF-06 may add); AF-07 baseline measurements should exist first so AF-06's "improvement" is measured against a number, not a guess (issue #109 §J: "AF-07 baseline before AF-06 optimization").
- **Touched files/contracts.** `backend/internal/service/attendance_service.go`, possibly a new unique index migration (additive, non-destructive — add constraint, do not alter existing columns). No change to the public attendance API response shape.
- **Migration order.** One additive migration (new unique index / idempotency-key column); must be the last migration in its PR and must be re-numbered against whatever AF-02/AF-04 merged first.
- **Rollback.** Drop the new index/column if it causes unexpected conflicts; existing attendance rows unaffected since the migration is additive, not a backfill-and-swap.
- **Parallel/serial.** Serial after AF-07's baseline measurement per issue #109 §J; otherwise independent of AF-02..AF-05.

## AF-07 — observability and performance baseline

- **Goal.** Request IDs, latency/error/DB metrics, PII-safe logs, protected pprof endpoint, k6 load/spike/soak scripts, frontend bundle/startup measurement — a baseline, not a guaranteed SLO (issue #109's performance targets are explicitly "proposed... not verified").
- **Acceptance.** Metrics emitted without PII/high-cardinality labels; pprof reachable only in a protected/non-production environment; one recorded k6 run against a synthetic dataset with hardware/dataset/concurrency documented; one recorded admin Web Vitals / Expo startup measurement.
- **Dependencies.** None beyond AF-01 (ownership map for where `platform/observability` lives); intentionally placed before AF-06's optimization step.
- **Touched files/contracts.** New `backend/internal/platform/observability/*` (or additive instrumentation in existing `middleware.go`); new `backend/tests/performance/*` scripts (matches issue #109's proposed `tests/performance/` path). No existing handler behavior changed, only instrumented.
- **Migration order.** None (metrics/logging only; no schema change).
- **Rollback.** Remove instrumentation/middleware; zero data migration risk.
- **Parallel/serial.** Fully parallel with AF-02..AF-05; only AF-06 depends on it.

## AF-08 — durable background work (conditional)

- **Goal.** Outbox + idempotent consumer pattern for noncritical async work (notifications/reporting projections), **only where justified** by AF-07's measurements — issue #109 is explicit that no Kafka/Redis mandate exists and this item is conditional ("AF-08 only if justified").
- **Acceptance.** If justified: an outbox table, a worker (`cmd/worker/main.go`, matching issue #109's proposed tree) with durable claim/lease, bounded retry, dead-letter handling, and a failure-injection test proving no message is silently dropped or double-processed.
- **Dependencies.** AF-07 baseline must show a concrete backlog/latency problem first; otherwise this item stays unopened (no speculative worker).
- **Touched files/contracts.** New `backend/cmd/worker/`, new outbox migration, existing `notification_service.go`/`report_repo.go` call sites changed only to enqueue instead of fire-and-forget (if any fire-and-forget goroutine is found — AF-00 did not confirm one exists today, so this is conditional, not a known fix).
- **Migration order.** One additive migration for the outbox table, after AF-02's flag table exists (worker rollout itself should be flag-gated).
- **Rollback.** Disable the flag gating the worker; fall back to the existing synchronous path if it still exists; this requires AF-08 to keep the old path alive until the new one is proven, not a hard cutover.
- **Parallel/serial.** Gated — do not open this child issue until AF-07 produces a number justifying it.

## AF-09 — customer distribution and upgrade runbook

- **Goal.** Versioned artifacts, config validation, compatibility matrix, migration tests, backup/restore and rollback rehearsal in nonproduction (issue #109 §H) — explicitly no customer deployment in this epic.
- **Acceptance.** A documented release flow (CI → review → artifact → pilot → backup/preflight → migration → deploy → smoke → flag activation → monitor) exercised in a nonproduction rehearsal; a SQLite backup/restore drill against all current migrations (AF-00 §5 item 3, "SQLite recovery proof") with timings and integrity checks recorded.
- **Dependencies.** AF-02 (flags gate rollout), AF-04 (per-install branding/config), AF-06 (correctness), AF-07 (baseline) — AF-09 is a late-stage integration item per issue #109 §J ("AF-02/03/04/05/06/07 → AF-09").
- **Touched files/contracts.** New `docs/reengineering/design/release-upgrade-recovery.md` (runbook, docs-only); no application code required for the rehearsal itself beyond a backup script already implied by AF-00's candidate task 3.
- **Migration order.** None new; this item exercises existing migrations, it doesn't add one.
- **Rollback.** N/A — this item documents and rehearses rollback, it is not itself a change to roll back.
- **Parallel/serial.** Serial, last — depends on most prior AF items landing first.

## AF-10 — selective extraction playbook

- **Goal.** Document decision triggers (measured bottleneck, isolation need, cost, operational readiness) for *if and when* a module is extracted into a separate service — explicitly **no actual microservice migration** in this epic.
- **Acceptance.** A decision-trigger document only; no code, no new deployable.
- **Dependencies.** AF-07 (needs real measurements to make triggers concrete, not speculative).
- **Touched files/contracts.** New `docs/reengineering/design/architecture-foundation-af-10-extraction-playbook.md`, docs-only.
- **Migration order.** None.
- **Rollback.** N/A (docs-only).
- **Parallel/serial.** Parallel with everything except it should cite AF-07's real numbers, so it reads best written after AF-07 lands — not a hard dependency, a quality one.

## Cross-cutting migration-numbering note

Every AF item above that adds a `.sql` migration (AF-02, AF-04, AF-06, AF-08) touches the same shared file set: `backend/internal/db/migrations/`. Per the Independent Change Strategy directive, these must be **serialized relative to each other on migration number** even though their business logic is independent — whichever merges first takes the next number; the next PR rebases and renumbers before merge. This is the one shared-file coordination point across all of AF-02..AF-10; everything else in the tables above is additive and non-overlapping by file.
