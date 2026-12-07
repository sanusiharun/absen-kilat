# KruHub — context card

Canonical project context for Evolv. Single source of truth; update when state,
decisions, or gotchas change. Detail lives in the code, issues, and `docs/`.

## Identity

- Product: KruHub (rebrand of AbsenKilat) — HR & attendance management system.
- Repo: https://github.com/sanusiharun/absen-kilat (canonical).
- Scope: employee attendance (check-in/out, photo, GPS), checkpoint corrections,
  shift/roster 24/7, overtime, leave, reporting/export, RBAC + per-user menu access.

## Stack

- Backend: Go, chi router, SQLite (WAL, 28 embedded migrations), layered
  transport → service → repo → DAO, `slog`, JWT HS256. Module
  `github.com/sanusi/absen-kilat/backend`. Runs as systemd `absen-api` on :8090.
- Admin: Next.js 16 / React 19 (desktop-first web), same-origin `/api/v1` +
  `/uploads` rewrites (`NEXT_PUBLIC_API_URL`, `API_ORIGIN`).
- Mobile (employee): Expo SDK 54 / React Native 0.81 (mobile-first PWA direction).

## Architecture

- Modular monolith (owner-approved, epic #109): explicit domain ownership,
  public module interfaces, no circular imports; extract services only on measured need.
- RBAC enforced server-side (`internal/authz` registry + DB assignments); UI menu
  is not the security boundary.
- Uploads stored under `UPLOAD_DIR` as `<year>/<month>/<uuid>.<ext>`, served at `/uploads/*`.
- API envelope + error contract are preserved; never changed without an approved migration.

## Current state

- Core flows live: attendance, checkpoint, shift S1–S6, roster, overtime, leave,
  reporting/export, access control, QR attendance, reminders/notifications.
- Architecture Foundation (epic #109): AF-00 audit (#170), AF-01 (#185), AF-02
  (#186), AF-03 (#189), and AF-04 API/frontend (#190/#191) are merged. Issue
  #174 is closed; do not repeat AF-04 implementation.
- AF-05 employee PWA is in draft PR #192. Code review found no actionable
  regressions; backend/frontend/structure CI and Vercel Preview checks pass.
  Physical Android Chrome and iOS Safari install/update smoke tests remain
  unverified; no merge or production deployment has occurred.
- AF-07 issue #177 remains open. The `feat/af07-auth-load` branch extends the
  existing load tool with opt-in authenticated `GET /api/v1/me`; an isolated
  synthetic run returned 25/25 HTTP 200 (p99 1.0 ms). This is local loopback
  evidence, not a production SLO. Protected pprof remains owner-gated.

## Active decisions

- Go modular monolith; admin = web (not PWA); employee = installable PWA.
- White-label: dedicated per-customer installs, no SaaS control plane, no source edits for branding.
- Owner-gated: deploy, credential changes, security-sensitive changes, schema changes outside plan.

## Gotchas

- `PUBLIC_BASE_URL` config exists but is unused; avatar/photo URLs are relative and
  resolved client-side (`mediaURL` in admin + mobile). Server does not return absolute URLs.
- CI omits `gofmt`/`go vet`; 8 Go files are unformatted (see AF-00 audit §6).
- `docs/reengineering/features/*` has stale claims vs current code (audit §2).
- Many legacy branches/worktrees exist; `main` = `a7f8219` (verified 2026-12-07).

## Next

- Keep #192 draft until Android/iOS install-update smoke tests are verified.
- Keep #177 open; protected pprof requires owner authorization. Review the
  authenticated-load slice without repeating merged AF-04 work.
