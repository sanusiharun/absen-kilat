# Admin UI guide (shadcn/ui)

Primitives live in `admin/components/ui/` (shadcn base-nova on Base UI; owned source). Add new ones with `npx shadcn@latest add <name>` and only when a page uses them.
Domain adapters in `admin/components/ui.tsx` and `fields.tsx` keep the existing prop contracts (`Card`, `CardHeader`, `Pill`, `Avatar`, `Empty`, `Spinner` = Skeleton loader, `ErrorBanner`/`SuccessBanner` = Alert, `Select` = NativeSelect, `Input`, `DateInput`).

Rules: semantic tokens from `app/globals.css` only (no raw colors); layout via `className`, no per-page field styling (`inputCls` was removed); shell is `components/admin-shell.tsx` (Sidebar, menus from server permissions).

Documented exceptions
- Dates stay native `<input type="date">`: value is `YYYY-MM-DD` with min/max and no timezone shift, and mobile pickers are better than a Calendar popover. Revisit only for range pickers.
- Selects stay `NativeSelect` (onChange contract, empty values, mobile UX); no searchable lists exist, so no Combobox.
- Charts keep Recharts directly (series semantics and colors from `--chart-*`); shadcn Chart wrapper not adopted.
- Domain components (GPS, QR, roster calendar, permission matrix) are composed from primitives, not replaced.
