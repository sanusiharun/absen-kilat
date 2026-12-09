# Admin shadcn/ui migration

## Component ownership and use

`components/ui/` contains the copied, app-owned shadcn primitives. Use these directly for new UI; `components/ui.tsx` and `components/fields.tsx` remain thin KruHub adapters to preserve existing field events, labels, date values, branding, and domain compositions.

- Shared shell: `Button`, `Sheet`, `Card`, `Avatar`, `Badge`, `Alert`, `Spinner`, and `Empty`.
- Forms: `Input`, `NativeSelect` (through `Select`), `Checkbox`, `RadioGroup`, and `Textarea`.
- Lists: `Table` and the existing pagination adapter.
- Overlays: `Dialog` for forms/reasons and `AlertDialog` for destructive or confirmation actions. Keep a `DialogTitle`/`AlertDialogTitle`; add a description when helpful. Dialog triggers should use `useDialogReturnFocus` when they are opened by controlled state so focus returns to the initiating control.

Keep domain-specific behavior in its current component: GPS capture, QR generation, charts/reports, permission matrix, attendance workflows, and roster scheduling are compositions, not generic primitives to replace.

## Route coverage

The migration applies to all existing admin routes: `/`, `/absensi`, `/akun-admin`, `/approval`, `/cuti`, `/dashboard`, `/device`, `/laporan`, `/laporan/cuti`, `/laporan/lembur`, `/laporan/pegawai/[id]`, `/lembur`, `/login`, `/lokasi`, `/pengaturan`, `/pengguna`, `/proyek`, `/qr`, `/roster`, `/shift`, and `/tim`.

Shared controls, cards, navigation, lists, and status/loading/error/empty compositions are used where each route has those surfaces. Dialog flows are used in attendance, approval, leave, overtime, location, user, roster, shift, banner deletion, and attendance reminders. Business handlers, API paths, permission checks, feature flags, labels, and validation remain in their domain pages.

## Native picker exceptions

Use the shared shadcn `Input` or adapter while retaining browser-native picker behavior for `date` (`pengguna`, `proyek`, `roster`, `tim`), `time` (`pengaturan`, `shift`), `datetime-local` (`absensi`), and `file` (`qr`). These controls rely on platform date/time selection and browser-managed file picking; keeping the existing input values avoids changing locale, timezone, min/max, or upload contracts. Simple dropdowns use shadcn `NativeSelect` via the shared `Select` adapter to preserve native `ChangeEvent<HTMLSelectElement>` handlers; no custom searchable combobox was added where the lists do not need one.

## Verification record

- `npm run lint` — pass.
- `npx tsc --noEmit` — pass.
- `API_ORIGIN=http://127.0.0.1:8090 npm run build` — pass; 23 prerendered pages and the dynamic employee-report route.
- `git diff --check` — pass.
- Synthetic browser checks at 390 CSS px: tested open/close, title/focus, Escape and trigger-focus restoration on shift, approval, leave, overtime, and attendance reminder dialogs; attendance reminder cancel also restored focus. The tested routes had no horizontal overflow. These checks do not establish live backend/API integration or role behavior.
- Representative account-page screenshots use synthetic data in `docs/visual-evidence/issue-202/` (1440/768/390, light/dark; login before/after). They are visual samples, not a full per-route acceptance run.
- Route JavaScript was compared against `origin/main` at `42b9a6ee721c4d56c18d96594df08588b5cbb10d`, using unique JS files referenced by each route's production HTML and gzip level 9. Approximate gzip totals: `/akun-admin` 190,875 → 240,218 bytes (+49,343); `/dashboard` 319,090 → 368,535 (+49,445); `/absensi` 194,145 → 246,068 (+51,923); `/shift` 194,396 → 248,345 (+53,949); `/proyek` 192,634 → 242,923 (+50,289). This includes the shared Base UI/shadcn component code and is not the browser's Brotli-transferred size; CI and Preview measurements remain pending.

No backend, employee PWA, production deployment, or merge is included in this change.
