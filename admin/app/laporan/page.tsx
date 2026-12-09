"use client";

import { Button } from "@/components/ui/button";
import { Table as ShadcnTable, TableBody as ShadcnTableBody, TableCell as ShadcnTableCell, TableHead as ShadcnTableHead, TableHeader as ShadcnTableHeader, TableRow as ShadcnTableRow } from "@/components/ui/table";

import { useState } from "react";
import {
  CartesianGrid,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { api } from "@/lib/api";
import { EXPORT_FORMATS, downloadReport, type ExportFormat } from "@/lib/download-report";
import { Section, useSection, useVisible } from "@/components/section";
import AdminShell from "@/components/admin-shell";
import { Card, CardHeader, Empty, ErrorBanner, LegendRow, Pill } from "@/components/ui";
import { Pagination, usePaged } from "@/components/pagination";
import { DateInput, Input } from "@/components/fields";
import { formatDate, formatDuration } from "@/lib/format";
import { rangeDays, rangeError, reportQuery, type ReportRange } from "@/lib/report-range";

type Report = { date: string; present: number; late: number; absent: number; total: number };
type Trend = { date: string; present: number; late: number; absent: number };
type UserReport = {
  user_id: string;
  name: string;
  email: string;
  department: string;
  present_days: number;
  late_days: number;
  absent_days: number;
  check_in_count: number;
  check_out_count: number;
  total_minutes: number;
  total_hours: number;
  last_check_in?: string;
};

const BLUE = "#3b82f6";
const ORANGE = "#f59e0b";
const PINK = "#ec4899";

const primaryBtnCls =
  "rounded-lg bg-indigo-600 px-3 py-2 text-sm font-semibold text-white hover:bg-indigo-700 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-500 disabled:cursor-not-allowed disabled:opacity-60";

export default function LaporanPage() {
  const [range, setRange] = useState<ReportRange>({ days: 14 });
  // Isi form tanggal; baru diterapkan lewat Cari/Enter.
  const [draft, setDraft] = useState({ from: "", to: "" });
  const [formError, setFormError] = useState("");
  const [search, setSearch] = useState("");
  const [exporting, setExporting] = useState<ExportFormat | null>(null);
  const [exportError, setExportError] = useState("");

  const query = reportQuery(range);
  const rangeKey = query.toString();
  const [usersRef, usersVisible] = useVisible();
  const daily = useSection(async (signal) => {
    const r = await api<{ reports: Report[] }>(`/admin/reports?${query}`, { signal });
    if (!signal.aborted) setDraft({ from: r.reports[0]?.date ?? "", to: r.reports.at(-1)?.date ?? "" });
    return r;
  }, rangeKey);
  const trendSection = useSection(
    (signal) => api<{ trends: Trend[] }>(`/admin/trends?${query}`, { signal }),
    rangeKey,
  );
  const userSection = useSection(
    (signal) => api<{ reports: UserReport[] }>(`/admin/reports/users?${query}`, { signal }),
    rangeKey,
    usersVisible,
  );
  const reports = daily.data?.reports ?? [];
  const userReports = userSection.data?.reports ?? [];
  const loading = daily.loading;

  // Rentang baru (objek baru) selalu memuat ulang, walau tanggalnya sama.
  function applyQuery(next: ReportRange) {
    setRange(next);
    if (reportQuery(next).toString() !== rangeKey) return;
    daily.reload();
    trendSection.reload();
    if (usersVisible) userSection.reload();
  }

  const from = reports[0]?.date;
  const to = reports.at(-1)?.date;
  const expectedDays = "days" in range ? range.days : rangeDays(range.from, range.to);
  const canDownload = !loading && !daily.error && reports.length === expectedDays && !!from && !!to;
  const periodLabel =
    "days" in range ? `${range.days} hari terakhir` : `${formatDate(range.from)} – ${formatDate(range.to)}`;

  const q = search.trim().toLowerCase();
  const filtered = q
    ? userReports.filter(
        (u) =>
          u.name.toLowerCase().includes(q) ||
          u.email.toLowerCase().includes(q) ||
          (u.department || "").toLowerCase().includes(q),
      )
    : userReports;
  const pagedDays = usePaged(reports, periodLabel);
  const pagedUsers = usePaged(filtered, `${periodLabel}|${q}`);

  function applyRange(e: React.FormEvent) {
    e.preventDefault();
    const message = rangeError(draft.from, draft.to);
    setFormError(message);
    if (!message) applyQuery({ ...draft });
  }

  async function exportReport(format: ExportFormat) {
    if (!canDownload || exporting || !from || !to) return;
    const { label } = EXPORT_FORMATS[format];
    setExporting(format);
    setExportError("");
    try {
      const query = new URLSearchParams({ from, to, format });
      await downloadReport(`/admin/reports/export?${query}`, format, `absen-${from}_${to}`);
    } catch (err) {
      setExportError(err instanceof Error ? err.message : `Gagal mengunduh ${label}.`);
    } finally {
      setExporting(null);
    }
  }

  return (
    <AdminShell
      title="Laporan"
      subtitle="Ringkasan harian presensi karyawan"
      actions={(menus) => (
        <>
          {menus.some((menu) => menu.key === "laporan" && menu.actions.includes("export")) &&
            (Object.keys(EXPORT_FORMATS) as ExportFormat[]).map((format) => (
              <Button
                key={format}
                type="button"
                onClick={() => exportReport(format)}
                disabled={!canDownload || exporting !== null}
                className={primaryBtnCls}
              >
                {exporting === format ? "Mengunduh" : "Ekspor"} {EXPORT_FORMATS[format].label}
                {exporting === format && "…"}
              </Button>
            ))}
        </>
      )}
    >
      <div role="alert">
        <ErrorBanner message={exportError} />
      </div>

      <Card className="mb-6 p-5">
        <form onSubmit={applyRange} noValidate className="flex flex-wrap items-end gap-3">
          {(["from", "to"] as const).map((key) => (
            <div key={key}>
              <label htmlFor={`r-${key}`} className="mb-1 block text-xs font-semibold text-slate-500 dark:text-slate-400">
                {key === "from" ? "Tanggal mulai" : "Tanggal akhir"}
              </label>
              <DateInput
                id={`r-${key}`}
                value={draft[key]}
                onChange={(e) => {
                  setDraft({ ...draft, [key]: e.target.value });
                  setFormError("");
                }}
                className="sm:w-40"
              />
            </div>
          ))}
          <Button type="submit" disabled={loading} className={primaryBtnCls}>
            Cari
          </Button>
          <div className="flex gap-2">
            {[7, 14, 30].map((n) => (
              <Button
                key={n}
                type="button"
                disabled={loading}
                aria-pressed={"days" in range && range.days === n}
                onClick={() => {
                  setFormError("");
                  applyQuery({ days: n });
                }}
                className="rounded-full border border-slate-300 px-3 py-2 text-xs font-medium text-slate-600 hover:bg-slate-50 disabled:opacity-60 aria-pressed:border-indigo-600 aria-pressed:text-indigo-600 dark:border-slate-700 dark:text-slate-300 dark:hover:bg-slate-800"
              >
                {n} Hari
              </Button>
            ))}
          </div>
          {formError && (
            <p role="alert" className="w-full text-sm font-medium text-red-600 dark:text-red-400">
              {formError}
            </p>
          )}
        </form>
      </Card>

      {/* Trend chart */}
      <Card className="mb-6 p-5">
        <h2 className="font-semibold text-slate-900 dark:text-slate-100">Grafik Tren Presensi</h2>
        <p className="mb-4 text-xs text-slate-500 dark:text-slate-400">{periodLabel}</p>
        <Section state={trendSection} minHeight={290}>
        {({ trends }) => trends.length === 0 ? (
          <Empty height={240} />
        ) : (
          <>
            <ResponsiveContainer width="100%" height={260}>
              <LineChart data={trends} margin={{ top: 4, right: 8, left: -22, bottom: 0 }}>
                <CartesianGrid strokeDasharray="3 3" stroke="#eef2f7" vertical={false} />
                <XAxis
                  dataKey="date"
                  tick={{ fontSize: 10, fill: "#94a3b8" }}
                  tickFormatter={(d: string) => d.slice(5)}
                  axisLine={false}
                  tickLine={false}
                />
                <YAxis
                  tick={{ fontSize: 10, fill: "#94a3b8" }}
                  allowDecimals={false}
                  axisLine={false}
                  tickLine={false}
                />
                <Tooltip
                  contentStyle={{ fontSize: 12, borderRadius: 8, border: "1px solid #e2e8f0" }}
                />
                <Line type="monotone" dataKey="present" name="Hadir" stroke={BLUE} strokeWidth={2} dot={false} />
                <Line type="monotone" dataKey="late" name="Terlambat" stroke={ORANGE} strokeWidth={2} dot={false} />
                <Line type="monotone" dataKey="absent" name="Tidak Hadir" stroke={PINK} strokeWidth={2} dot={false} />
              </LineChart>
            </ResponsiveContainer>
            <LegendRow
              items={[
                { label: "Hadir", color: BLUE },
                { label: "Terlambat", color: ORANGE },
                { label: "Tidak Hadir", color: PINK },
              ]}
            />
          </>
        )}
        </Section>
      </Card>

      {/* Daily summary table */}
      <Card className="mt-6">
        <CardHeader title="Ringkasan Harian" subtitle={periodLabel} />
        <div className="overflow-x-auto">
          <Section state={daily} minHeight={480}>
          {() => (
            <ShadcnTable className="w-full text-sm">
              <ShadcnTableHeader>
                <ShadcnTableRow className="border-b border-slate-100 text-left text-xs font-semibold uppercase tracking-wide text-slate-500 dark:border-slate-800 dark:text-slate-400">
                  <ShadcnTableHead className="px-6 py-3">Tanggal</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3 text-center">Total</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3 text-center">Hadir</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3 text-center">Terlambat</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3 text-center">Tidak Hadir</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3 text-right">Kehadiran</ShadcnTableHead>
                </ShadcnTableRow>
              </ShadcnTableHeader>
              <ShadcnTableBody>
                {pagedDays.rows.map((r) => {
                  const pct = r.total > 0 ? Math.round((r.present / r.total) * 100) : 0;
                  return (
                    <ShadcnTableRow key={r.date} className="border-b border-slate-50 transition-colors hover:bg-slate-50/60 dark:border-slate-800 dark:hover:bg-slate-800/40">
                      <ShadcnTableCell className="px-6 py-3 font-medium text-slate-900 dark:text-slate-100">{formatDate(r.date)}</ShadcnTableCell>
                      <ShadcnTableCell className="px-6 py-3 text-center text-slate-600 dark:text-slate-300">{r.total}</ShadcnTableCell>
                      <ShadcnTableCell className="px-6 py-3 text-center">
                        <Pill className="bg-blue-100 text-blue-700 dark:bg-blue-500/15 dark:text-blue-400">{r.present}</Pill>
                      </ShadcnTableCell>
                      <ShadcnTableCell className="px-6 py-3 text-center">
                        <Pill className="bg-orange-100 text-orange-700 dark:bg-orange-500/15 dark:text-orange-400">{r.late}</Pill>
                      </ShadcnTableCell>
                      <ShadcnTableCell className="px-6 py-3 text-center">
                        <Pill className="bg-pink-100 text-pink-700 dark:bg-pink-500/15 dark:text-pink-400">{r.absent}</Pill>
                      </ShadcnTableCell>
                      <ShadcnTableCell className="px-6 py-3">
                        <div className="flex items-center justify-end gap-2">
                          <div className="h-1.5 w-24 overflow-hidden rounded-full bg-slate-100 dark:bg-slate-800">
                            <div
                              className="h-full rounded-full bg-indigo-500"
                              style={{ width: `${pct}%` }}
                            />
                          </div>
                          <span className="w-10 text-right text-xs font-semibold text-slate-600 dark:text-slate-300">{pct}%</span>
                        </div>
                      </ShadcnTableCell>
                    </ShadcnTableRow>
                  );
                })}
                {reports.length === 0 && (
                  <ShadcnTableRow>
                    <ShadcnTableCell colSpan={6} className="px-6 py-10 text-center text-slate-400 dark:text-slate-500">
                      Belum ada data laporan
                    </ShadcnTableCell>
                  </ShadcnTableRow>
                )}
              </ShadcnTableBody>
            </ShadcnTable>
          )}
          </Section>
        </div>
        {!loading && <Pagination {...pagedDays.pager} />}
      </Card>

      {/* Per-user report table */}
      <div ref={usersRef}>
      <Card className="mt-6">
        <CardHeader
          title="Laporan per Pengguna"
          subtitle={`Rekap kehadiran tiap karyawan (${periodLabel})`}
          right={
            <Input
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Cari nama atau email..."
              className="w-56"
            />
          }
        />
        <div className="overflow-x-auto">
          <Section state={userSection} minHeight={320}>
          {() => (
            <ShadcnTable className="w-full text-sm">
              <ShadcnTableHeader>
                <ShadcnTableRow className="border-b border-slate-100 text-left text-xs font-semibold uppercase tracking-wide text-slate-500 dark:border-slate-800 dark:text-slate-400">
                  <ShadcnTableHead className="px-6 py-3">Nama</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3">Departemen</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3 text-center">Hari Hadir</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3 text-center">Terlambat</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3 text-center">Absen</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3 text-center">Total Jam</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3 text-center">Check-in</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3 text-center">Check-out</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3 text-right">Terakhir Absen</ShadcnTableHead>
                </ShadcnTableRow>
              </ShadcnTableHeader>
              <ShadcnTableBody>
                {pagedUsers.rows.map((u) => (
                  <ShadcnTableRow
                    key={u.user_id}
                    className="border-b border-slate-50 transition-colors hover:bg-slate-50/60 dark:border-slate-800 dark:hover:bg-slate-800/40"
                  >
                    <ShadcnTableCell className="px-6 py-3">
                      <div className="font-medium text-slate-900 dark:text-slate-100">{u.name}</div>
                      <div className="text-xs text-slate-400 dark:text-slate-500">{u.email}</div>
                    </ShadcnTableCell>
                    <ShadcnTableCell className="px-6 py-3 text-slate-600 dark:text-slate-300">
                      {u.department || "-"}
                    </ShadcnTableCell>
                    <ShadcnTableCell className="px-6 py-3 text-center">
                      <Pill className="bg-blue-100 text-blue-700 dark:bg-blue-500/15 dark:text-blue-400">
                        {u.present_days}
                      </Pill>
                    </ShadcnTableCell>
                    <ShadcnTableCell className="px-6 py-3 text-center">
                      <Pill className="bg-orange-100 text-orange-700 dark:bg-orange-500/15 dark:text-orange-400">
                        {u.late_days}
                      </Pill>
                    </ShadcnTableCell>
                    <ShadcnTableCell className="px-6 py-3 text-center">
                      <Pill className="bg-pink-100 text-pink-700 dark:bg-pink-500/15 dark:text-pink-400">
                        {u.absent_days}
                      </Pill>
                    </ShadcnTableCell>
                    <ShadcnTableCell
                      className="px-6 py-3 text-center font-medium text-slate-600 dark:text-slate-300"
                      title={`${u.total_hours} jam`}
                    >
                      {formatDuration(u.total_minutes)}
                    </ShadcnTableCell>
                    <ShadcnTableCell className="px-6 py-3 text-center text-slate-600 dark:text-slate-300">
                      {u.check_in_count}
                    </ShadcnTableCell>
                    <ShadcnTableCell className="px-6 py-3 text-center text-slate-600 dark:text-slate-300">
                      {u.check_out_count}
                    </ShadcnTableCell>
                    <ShadcnTableCell className="px-6 py-3 text-right text-xs font-medium text-slate-600 dark:text-slate-300">
                      {u.last_check_in || "-"}
                    </ShadcnTableCell>
                  </ShadcnTableRow>
                ))}
                {filtered.length === 0 && (
                  <ShadcnTableRow>
                    <ShadcnTableCell colSpan={9} className="px-6 py-10 text-center text-slate-400 dark:text-slate-500">
                      {q ? `Tidak ada hasil untuk "${q}"` : "Belum ada data pengguna"}
                    </ShadcnTableCell>
                  </ShadcnTableRow>
                )}
              </ShadcnTableBody>
            </ShadcnTable>
          )}
          </Section>
        </div>
        {!userSection.loading && <Pagination {...pagedUsers.pager} />}
      </Card>
      </div>
    </AdminShell>
  );
}
