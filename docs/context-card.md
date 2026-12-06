# KruHub — context card

Canonical project context for Evolv. Single source of truth; update when state,
decisions, or gotchas change. Detail lives in the code, issues, and `docs/`.

## Identity

- Product: KruHub (rebrand of AbsenKilat) — HR & attendance management system.
- Repo: https://github.com/sanusiharun/absen-kilat (canonical).
- Scope: employee attendance (check-in/out, photo, GPS), checkpoint corrections,
  shift/roster 24/7, overtime, leave, reporting/export, RBAC + per-user menu access.

## Stack

- Backend: Go, chi router, SQLite (WAL, 22 embedded migrations), layered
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
- Active initiative: Architecture Foundation (AF-00…AF-10, epic #109).
  AF-00 audit merged (#170); AF-01 module-map + import-boundary CI (#185) and
  AF-02 feature-flag/entitlement model (#186) in flight; AF-03…AF-10 serialized behind them.

## Active decisions

- Go modular monolith; admin = web (not PWA); employee = installable PWA.
- White-label: dedicated per-customer installs, no SaaS control plane, no source edits for branding.
- Owner-gated: deploy, credential changes, security-sensitive changes, schema changes outside plan.

## Gotchas

- `PUBLIC_BASE_URL` config exists but is unused; avatar/photo URLs are relative and
  resolved client-side (`mediaURL` in admin + mobile). Server does not return absolute URLs.
- CI omits `gofmt`/`go vet`; 8 Go files are unformatted (see AF-00 audit §6).
- `docs/reengineering/features/*` has stale claims vs current code (audit §2).
- Many legacy branches/worktrees exist; `main` = `d462852` (2026-12-06).

## Next

- Land AF-01/AF-02, then proceed AF-03…AF-10 in dependency order.
- Owner to close verified-done issues (#1–#5, #13, #40) after visual check.
