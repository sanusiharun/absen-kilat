"use client";

/* Halaman laporan berbasis tabel (cuti, lembur, ringkasan pegawai): filter
 * rentang tanggal dan ekspor. Cakupan data ditentukan server. */

import { useEffect, useState } from "react";
import { api } from "@/lib/api";
import AdminShell from "@/components/admin-shell";
import { DateInput } from "@/components/fields";
import { Pagination, usePaged } from "@/components/pagination";
import { Section, useSection } from "@/components/section";
import { Card, CardHeader, ErrorBanner } from "@/components/ui";
import { EXPORT_FORMATS, downloadReport, type ExportFormat } from "@/lib/download-report";
import { rangeError } from "@/lib/report-range";

type Table = { title: string; columns: string[]; rows: string[][] };

const btnCls =
  "rounded-lg bg-indigo-600 px-3 py-2 text-sm font-semibold text-white hover:bg-indigo-700 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-500 disabled:cursor-not-allowed disabled:opacity-60";

/** true bila pemakai punya menu.laporan.view; dipakai untuk menampilkan tautan ringkasan. */
export function useCanViewReports() {
  const [can, setCan] = useState(false);
  useEffect(() => {
    api<{ menus: { key: string; actions: string[] }[] }>("/me/permissions").then(
      (p) => setCan((p.menus ?? []).some((m) => m.key === "laporan" && m.actions.includes("view"))),
      () => {},
    );
  }, []);
  return can;
}

function currentMonth() {
  const now = new Date();
  const day = (d: Date) => d.toLocaleDateString("en-CA"); // YYYY-MM-DD lokal
  return {
    from: day(new Date(now.getFullYear(), now.getMonth(), 1)),
    to: day(new Date(now.getFullYear(), now.getMonth() + 1, 0)),
  };
}

function ReportTable({ table, title, resetKey }: { table: Table; title: string; resetKey: string }) {
  const paged = usePaged(table.rows, resetKey);
  return (
    <Card className="mb-6">
      <CardHeader title={title} />
      <div className="overflow-x-auto">
        <table className="w-full text-sm">
          <thead>
            <tr className="border-b border-slate-100 text-left text-xs font-semibold uppercase tracking-wide text-slate-500 dark:border-slate-800 dark:text-slate-400">
              {table.columns.map((c) => (
                <th key={c} className="px-6 py-3">
                  {c.replaceAll("_", " ")}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {paged.rows.map((row, i) => (
              <tr key={paged.start + i} className="border-b border-slate-50 dark:border-slate-800">
                {row.map((cell, j) => (
                  <td key={j} className="px-6 py-3 text-slate-600 dark:text-slate-300">
                    {cell || "-"}
                  </td>
                ))}
              </tr>
            ))}
            {table.rows.length === 0 && (
              <tr>
                <td colSpan={table.columns.length} className="px-6 py-10 text-center text-slate-400 dark:text-slate-500">
                  Tidak ada data pada rentang ini
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
      <Pagination {...paged.pager} />
    </Card>
  );
}

export default function RangeReport({
  title,
  subtitle,
  path,
  filename,
}: {
  title: string;
  subtitle: string;
  /** Endpoint JSON; ekspornya di `${path}/export`. */
  path: string;
  filename: string;
}) {
  const [range, setRange] = useState(currentMonth);
  const [draft, setDraft] = useState(range);
  const [formError, setFormError] = useState("");
  const [exporting, setExporting] = useState<ExportFormat | null>(null);
  const [exportError, setExportError] = useState("");
  const query = new URLSearchParams(range).toString();
  const report = useSection(
    (signal) => api<Table | { sections: Table[] }>(`${path}?${query}`, { signal }),
    `${path}?${query}`,
  );

  function applyRange(e: React.FormEvent) {
    e.preventDefault();
    const message = rangeError(draft.from, draft.to);
    setFormError(message);
    if (message) return;
    if (draft.from === range.from && draft.to === range.to) report.reload();
    else setRange({ ...draft });
  }

  async function exportReport(format: ExportFormat) {
    setExporting(format);
    setExportError("");
    try {
      await downloadReport(`${path}/export?${query}&format=${format}`, format, `${filename}-${range.from}_${range.to}`);
    } catch (err) {
      setExportError(err instanceof Error ? err.message : "Gagal mengunduh berkas.");
    } finally {
      setExporting(null);
    }
  }

  return (
    <AdminShell
      title={title}
      subtitle={subtitle}
      actions={(menus) =>
        menus.some((m) => m.key === "laporan" && m.actions.includes("export")) &&
        (Object.keys(EXPORT_FORMATS) as ExportFormat[]).map((format) => (
          <button
            key={format}
            type="button"
            onClick={() => exportReport(format)}
            disabled={report.loading || !!report.error || exporting !== null}
            className={btnCls}
          >
            {exporting === format ? "Mengunduh…" : `Ekspor ${EXPORT_FORMATS[format].label}`}
          </button>
        ))
      }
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
          <button type="submit" disabled={report.loading} className={btnCls}>
            Cari
          </button>
          {formError && (
            <p role="alert" className="w-full text-sm font-medium text-red-600 dark:text-red-400">
              {formError}
            </p>
          )}
        </form>
      </Card>
      <Section state={report}>
        {(data) =>
          ("sections" in data ? data.sections : [{ ...data, title }]).map((t) => (
            <ReportTable key={t.title} table={t} title={t.title} resetKey={query} />
          ))
        }
      </Section>
    </AdminShell>
  );
}
