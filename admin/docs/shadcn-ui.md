# Admin shadcn/ui standard (issue #207, follows #202)

`components/ui/` holds the official shadcn/ui **Base UI** primitives for the
existing `base-nova` style (`components.json`). Files there are added with
`npx shadcn add <name>` and must stay identical to the registry
(`npx shadcn add <name> --dry-run` reports "identical"). Do not restyle them
per page; KruHub branding comes from the theme tokens in `app/globals.css`.
`components/ui.tsx`, `components/fields.tsx` and
`components/attendance-charts.tsx` are thin KruHub adapters that compose the
official primitives; pages may also use the primitives directly.

References: https://ui.shadcn.com/docs/components (Base UI pages) and the
`base-nova` registry examples (`https://ui.shadcn.com/r/styles/base-nova/<name>-example.json`).

## Usage rules

- **Button**: use `variant` (`default`, `outline`, `secondary`, `ghost`,
  `destructive`, `link`) and `size` (`xs`, `sm`, `default`, `lg`, `icon*`).
  Only layout classes (`w-full`, `flex-1`, margins) belong in `className`.
  A link that looks like a button is `<Button nativeButton={false} render={<Link … />}>`.
- **Select** (`fields.tsx`): `value: string`, `onValueChange(value)`,
  `options`. `""` is the "none/all" option (Base UI `null` item).
- **DatePicker** (`fields.tsx`): official Calendar + Popover composition,
  value `YYYY-MM-DD` in local time (`lib/date-only.ts`, never via UTC),
  Indonesian locale, month/year dropdowns, `min`/`max`, optional `clearable`.
- **TimeInput** (`fields.tsx`): official "Calendar – With Time" InputGroup
  composition for `HH:mm`.
- **Tabs**: real panel switches use `Tabs`/`TabsList`/`TabsTrigger`/
  `TabsContent` (default variant). Toggles that filter one view (report
  presets) use `ToggleGroup`. Navigation links are never ARIA tabs.
- **AlertDialog**: irreversible or bulk actions (delete, revoke, send
  reminders). Cancel sends nothing; confirm sends one request and is disabled
  while busy. **Dialog**: forms and reason-required rejections.
- **Chart**: `ChartContainer` + `ChartConfig` with `--chart-*` colours,
  `ChartTooltipContent`, `ChartLegendContent` (see `attendance-charts.tsx`).
- **Sidebar**: `AdminShell` follows the official `sidebar-07` block
  (`collapsible="icon"`, `SidebarRail`, `SidebarTrigger`, brand
  `SidebarMenuButton size="lg"`, NavUser `DropdownMenu`). Menus come from
  `GET /me/permissions`; do not hard-code them.

## Component inventory

Status: COMPLIANT (verified) · FIXED (verified) · MIGRATE (gap, planned) ·
DOMAIN (justified composition) · NOT VERIFIED.
Evidence: `docs/visual-evidence/issue-207/` (before/after, synthetic data)
and the Playwright checks listed below.

| Family | Routes / call sites | Before | Official target | Status | Package |
|---|---|---|---|---|---|
| Sidebar | `AdminShell` (all routes) | Sidebar primitives, offcanvas only, mobile-only trigger, custom brand/footer divs | sidebar-07: icon collapse, rail, tooltips, NavUser dropdown | FIXED | FE-01 |
| Tabs | cuti, lembur, proyek, tim (`?tab=`), approval (status + view) | Button rows with active classes, `aria-pressed` | Tabs default variant | FIXED | FE-02 |
| Toggle Group | laporan 7/14/30-day presets | `aria-pressed` buttons | ToggleGroup "Date Range" | FIXED | FE-02 |
| Select | absensi (filters, override), dashboard days, lokasi type, pengaturan (2), pengguna (status, role ×3, manager), proyek assignment (×3), roster (filter, form), shift location | NativeSelect / native `<option>` | Select + items | FIXED | FE-03 |
| Native Select | `components/ui/native-select.tsx` | used by the old adapter | removed (unused) | FIXED | FE-03 |
| Date Picker | absensi from/to + override date, laporan, laporan/cuti, laporan/lembur, laporan/pegawai, pengguna join date, proyek (×4), roster (×2), tim | native `type=date` / `datetime-local` | Calendar + Popover | FIXED | FE-05 |
| Time input | pengaturan work start/end, shift start/end, absensi override time | Input `type=time` | InputGroup + Input `type=time` ("With Time") | FIXED | FE-05 |
| Alert Dialog | banner delete, attendance reminder | AlertDialog | AlertDialog | COMPLIANT | FE-04 |
| Alert Dialog | roster unassign, QR revoke | one-click DELETE | AlertDialog destructive | FIXED | FE-04 |
| Alert Dialog | approve (absensi/cuti/lembur/checkpoint), activate/deactivate toggles | one-click, no confirmation | — | DOMAIN: unchanged behaviour; adding confirmation is a product decision | FE-04 |
| Chart | dashboard trend line, status donut, location bars; laporan trend line | raw ResponsiveContainer, hex colours, custom LegendRow | ChartContainer/Config/Tooltip/Legend | FIXED | FE-06 |
| Button | 69 call sites in 20 files | per-page bg/rounded/padding overrides, `primaryBtnCls`/`secondaryBtnCls` | official variants/sizes | FIXED | FE-07 |
| Dialog | absensi override, approval/cuti/lembur reject, lokasi form + QR, pengguna add/edit, roster assign, shift form, menu access | custom header + close button, custom padding/footer | DialogHeader/Footer, default close, DialogClose, scroll body | FIXED | FE-08 |
| Button / Toggle Group | activate/deactivate (shift, lokasi, pengguna), pengaturan workdays | template-string colour overrides missed by FE-07; workdays as pressed Buttons | `variant` destructive/outline; ToggleGroup `multiple` outline | FIXED | FE-09 |
| Field / Label | all dialog forms + checkpoint inline reject | `<label className=…>` + ad hoc errors | Field, FieldLabel, FieldError | FIXED | FE-08 |
| Field / Label | page forms: absensi filters, pengaturan, qr, akun-admin, laporan; checkbox labels (shift, lokasi, pengguna, roster user list) | `<label className=…>` wrappers, ad hoc spacing/errors | Field, FieldLabel, FieldError, FieldDescription, FieldSet/FieldLegend, horizontal Field + Checkbox | FIXED | FE-09 |
| Card | all pages via `Card`/`CardHeader`/`StatCard` adapters | official Card; StatCard = "Section Cards" (CardHeader/Description/Title/Action) | Card | COMPLIANT (re-audited; adapter only removes default gap/padding so pages set their own) | — |
| Progress | device proportion, laporan per-day attendance | div bars | Progress (with aria value + label) | FIXED | FE-10 |
| Alert | dialog error divs | custom tinted divs | Alert | FIXED | FE-08 |
| Alert | `ErrorBanner`/`SuccessBanner` (all pages), approval success div | Alert with colour/padding overrides; raw div | Alert default/destructive + icon + AlertAction | FIXED | FE-10 |
| Empty | approval, checkpoint queue, cuti, lembur, tim, proyek (×3), lokasi QR | custom icon tile + paragraphs | Empty (EmptyMedia icon, EmptyTitle, EmptyDescription) via `EmptyState` | FIXED | FE-11 |
| Empty (table rows) | absensi, pengguna, lokasi, shift, roster, device, laporan, dashboard, range reports | `TableCell colSpan` + centred text | data-table "No results" row | COMPLIANT (official data-table pattern) | — |
| Badge | `Pill` adapter (status tones), dashboard role/status, menu-access override tag | Badge + shape overrides; raw `rounded-full` spans | Badge (official size/shape); `default`/`secondary`/`destructive` variants; status tones via colour tokens | FIXED (shape) / DOMAIN (status colour tones: success/warning/info have no official variant) | FE-12 |
| Table | all list pages | official Table | Table | COMPLIANT (spot-checked) | — |
| Pagination | `components/pagination.tsx` | official Pagination + Button/Input | Pagination | COMPLIANT (spot-checked) | — |
| Avatar | `ui.tsx` adapter | official Avatar + name-hash colour fallback | Avatar | DOMAIN (fallback colour) | — |
| Checkbox / Radio Group | pengaturan absen mode, roster, shift, lokasi, pengguna | official primitives in custom `<label>` cards | Field horizontal; Radio Group "Choice Card" (FieldLabel > Field > FieldContent/FieldTitle/FieldDescription) | FIXED | FE-09 |
| Skeleton | `Spinner` adapter | official Skeleton | Skeleton | COMPLIANT | — |
| Input / Textarea | all forms | official primitives; qr photo `type=file` had full restyle | Input / Textarea (remaining classes are layout only: `pl-9` with search icon, `resize-none`, `font-mono`) | FIXED | FE-12 |

Domain compositions kept on purpose: GPS capture, QR generation, permission
matrix (`menu-access.tsx`), attendance photo/map details, the employee status
grid. `hooks/use-mobile.ts` differs from the registry copy (uses
`useSyncExternalStore` to satisfy the React hooks lint rules); behaviour is
the same 768 px breakpoint.

## Verification (FE-01 to FE-06)

Production build (`next build && next start`) with every `/api/v1/*` call
answered by deterministic synthetic fixtures in Playwright (no backend, no
real data), timezone Asia/Jakarta, locale id-ID, clock fixed at
2026-12-10 09:00 WIB.

- Interaction checks, 1440 and 390 px (26/26 pass, three consecutive
  runs): Select mouse/keyboard selection and "Semua" reset reflected in the
  request query; DatePicker pick, min constraint, clear, Escape focus
  return, month/year dropdown to leap day 2028-02-29 written to URL and
  request; Tabs URL state, keyboard activation, single tab panel; dashboard
  days Select number contract; ToggleGroup preset; nested approval tabs.
- Interaction checks, 1440/768/390 px (35/35 pass): three ChartContainers;
  trend tooltip for 2026-12-10 equals fixture (Hadir 10, Terlambat 0, Tidak
  Hadir 0); donut total 12; location bars sorted desc with "Kantor Pusat 42";
  sidebar collapse/expand (button and Ctrl+B), active nested route, all menu
  hrefs present; mobile sheet navigation closes the sheet; NavUser menu;
  roster unassign and QR revoke cancel sends no DELETE, confirm sends
  exactly one (double-click included); reminder posts once.
- Screenshots: 19 routes × 1440/768/390 × light/dark before and after with
  no horizontal overflow and no console errors; a representative subset and
  the interactive states are committed under `docs/visual-evidence/issue-207/`.
- `npm run lint -- --max-warnings=0`, `npx tsc --noEmit`, `npm run build`,
  `node --test lib/*.test.mjs` (17 pass, including `date-only` boundaries).

Not covered: real backend data and role combinations other than a
super-admin menu set; screen-reader output beyond accessible names/roles.

## Verification (FE-07, FE-08)

Same harness. Dialog checks at 1440 light and 390 dark (24/24 pass) for
approval/cuti/lembur reject, absensi override, pengguna add/edit/akses,
lokasi add, shift add, roster assign, plus the lokasi QR dialog: title,
DialogHeader and DialogFooter present, exactly one default close button,
every FieldLabel `for` resolves to a control, dialog fits the viewport,
Escape closes and returns focus to the trigger, Batal closes; reject
dialogs send nothing with an empty reason (FieldError + `aria-invalid`, or
native `required`) and exactly one request on double-click submit. FE-01..06
suites re-run on this build: 26/26 and 35/35. Full 19-route matrix
(114 shots) re-captured: no overflow, no console errors. Images:
`dialog-*.webp`, `fe07-*-{before,after}.webp`.

## Verification (FE-09)

Checks at 1440 light and 390 dark (10/10 pass): pengaturan workdays
ToggleGroup (5 pressed from fixture, toggle Sab on / Sen off) and "Datang
Saja" choice card are reflected in the saved settings payload
(`workdays` = tue..sat, `absen_mode` = checkin_only); clicking checkbox
labels toggles the checkbox (shift filter, shift dialog, roster user list
with the "(n dipilih)" legend); absensi filters keep labels and no overflow;
laporan date picker opens from its label. Regression on the same build:
FE-01..06 26/26 and 35/35 (three runs), FE-08 24/24. Images: `fe09-*.webp`.

## Verification (FE-10)

1440 light / 390 dark (10/10): device and laporan bars are `role=progressbar`
with `aria-valuenow` equal to the computed value (device top = 100, laporan
= round(present/total*100)); approve shows the success Alert
(`role=status`); a 500 from `/admin/shifts` shows the destructive Alert.
Success uses the default Alert with a `text-success` icon (no official
success variant). Images: `fe10-*.webp`.

## Verification (FE-11)

With every list endpoint answering empty (1440 light / 390 dark, 16/16):
each page renders `[data-slot=empty]` with the expected title (approval,
cuti, lembur, tim, proyek, lokasi QR with icon media, checkpoint tab).
Regression on the same build: 26/26, 35/35, FE-08 24/24, FE-09 10/10,
FE-10 10/10. Images: `fe11-*.webp`.

## Verification (FE-12)

Production build: all suites re-run green (26/26, 35/35, FE-08 24/24,
FE-09 10/10, FE-10 10/10, FE-11 16/16); 19-route × 3-width × 2-theme
matrix (114 shots) has no overflow and no console errors.
