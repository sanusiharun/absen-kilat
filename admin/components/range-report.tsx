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
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { EXPORT_FORMATS, downloadReport, type ExportFormat } from "@/lib/download-report";
import { rangeError } from "@/lib/report-range";

type Table = { title: string; columns: string[]; rows: string[][] };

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
      <Table>
        <TableHeader>
          <TableRow className="border-border text-left text-xs font-semibold uppercase tracking-wide text-muted-foreground hover:bg-transparent">
            {table.columns.map((c) => (
              <TableHead key={c} className="px-6 py-3 font-semibold text-muted-foreground">
                {c.replaceAll("_", " ")}
              </TableHead>
            ))}
          </TableRow>
        </TableHeader>
        <TableBody>
          {paged.rows.map((row, i) => (
            <TableRow key={paged.start + i} className="border-border/60">
              {row.map((cell, j) => (
                <TableCell key={j} className="px-6 py-3 text-muted-foreground whitespace-normal">
                  {cell || "-"}
                </TableCell>
              ))}
            </TableRow>
          ))}
          {table.rows.length === 0 && (
            <TableRow>
              <TableCell colSpan={table.columns.length} className="px-6 py-10 text-center text-muted-foreground whitespace-normal">
                Tidak ada data pada rentang ini
              </TableCell>
            </TableRow>
          )}
        </TableBody>
      </Table>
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
          <Button
            key={format}
            type="button"
            onClick={() => exportReport(format)}
            disabled={report.loading || !!report.error || exporting !== null}
            size="lg"
            className="font-semibold"
          >
            {exporting === format ? "Mengunduh…" : `Ekspor ${EXPORT_FORMATS[format].label}`}
          </Button>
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
              <Label htmlFor={`r-${key}`} className="mb-1 block text-xs font-semibold text-muted-foreground">
                {key === "from" ? "Tanggal mulai" : "Tanggal akhir"}
              </Label>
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
          <Button type="submit" disabled={report.loading} size="lg" className="font-semibold">
            Cari
          </Button>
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
