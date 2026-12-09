"use client";

import { Button } from "@/components/ui/button";
import { Input as ShadcnInput } from "@/components/ui/input";
import { Table as ShadcnTable, TableBody as ShadcnTableBody, TableCell as ShadcnTableCell, TableHead as ShadcnTableHead, TableHeader as ShadcnTableHeader, TableRow as ShadcnTableRow } from "@/components/ui/table";

/* Halaman Tim Saya (#34): keadaan absensi tim per tanggal. Cakupan tim
 * ditentukan server (supervisor hanya bawahannya). Tab & tanggal disimpan di
 * URL (?tab=&date=). */

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Fragment, Suspense, useEffect, useState } from "react";
import { api, mediaURL } from "@/lib/api";
import AdminShell from "@/components/admin-shell";
import { Avatar, Card, ErrorBanner, Pill, Spinner, inputCls } from "@/components/ui";
import { Pagination, usePaged } from "@/components/pagination";
import { useCanViewReports } from "@/components/range-report";
import { formatTimeOnly } from "@/lib/format";

type Status = "absent" | "late" | "in" | "out" | "leave";

type TeamRecord = {
  occurred_at: string;
  photo_url?: string;
  address?: string;
  approval_status: string;
} | null;

type Row = {
  user: { id: string; name: string; email: string; avatar_url?: string; position?: string };
  status: Status;
  scheduled_start: string | null;
  delta_minutes: number | null;
  check_in: TeamRecord;
  check_out: TeamRecord;
};

const STATUS_META: Record<Status, { label: string; cls: string }> = {
  absent: { label: "Belum absen", cls: "bg-red-100 text-red-700 dark:bg-red-500/15 dark:text-red-400" },
  late: { label: "Telat", cls: "bg-orange-100 text-orange-700 dark:bg-orange-500/15 dark:text-orange-400" },
  in: { label: "Hadir", cls: "bg-emerald-100 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-400" },
  out: { label: "Sudah keluar", cls: "bg-blue-100 text-blue-700 dark:bg-blue-500/15 dark:text-blue-400" },
  leave: { label: "Cuti", cls: "bg-violet-100 text-violet-700 dark:bg-violet-500/15 dark:text-violet-400" },
};

// Urutan baris: yang butuh tindakan lebih dulu.
const ORDER: Status[] = ["absent", "late", "in", "out", "leave"];
const needsAction = (r: Row) => r.status === "absent" || r.status === "late";

const TABS: { key: "all" | Status; label: string; empty: string }[] = [
  {
    key: "all",
    label: "Semua",
    empty:
      "Belum ada anggota aktif dalam cakupan Anda. Supervisor hanya melihat pegawai yang atasannya diatur ke akun ini.",
  },
  { key: "absent", label: "Belum absen", empty: "Tidak ada anggota berstatus belum absen pada tanggal ini." },
  { key: "late", label: "Telat", empty: "Tidak ada anggota berstatus telat pada tanggal ini." },
  { key: "out", label: "Sudah keluar", empty: "Belum ada anggota yang check-out pada tanggal ini." },
  { key: "leave", label: "Cuti", empty: "Tidak ada anggota dengan cuti disetujui tanpa absensi pada tanggal ini." },
];

const linkCls = "text-xs font-semibold text-indigo-600 hover:underline dark:text-indigo-400";

function time(iso?: string | null) {
  return iso ? formatTimeOnly(iso) : "—";
}

function Delta({ row }: { row: Row }) {
  const d = row.delta_minutes;
  if (d === null) return <span className="text-slate-400">—</span>;
  const cls =
    row.status === "late"
      ? "text-orange-600 dark:text-orange-400"
      : d <= 0
        ? "text-emerald-600 dark:text-emerald-400"
        : "text-slate-600 dark:text-slate-300";
  return <span className={`font-semibold ${cls}`}>{d > 0 ? `+${d}` : d} mnt</span>;
}

function TeamView() {
  const canViewReports = useCanViewReports();
  const params = useSearchParams();
  const today = new Date().toLocaleDateString("en-CA"); // YYYY-MM-DD lokal
  const date = params.get("date") || today;
  const tab = TABS.find((t) => t.key === params.get("tab")) ?? TABS[0];

  // Hasil disimpan bersama tanggalnya: selama tanggal belum cocok = memuat.
  const [result, setResult] = useState<{ date: string; rows: Row[]; error: string } | null>(null);

  useEffect(() => {
    let stale = false;
    api<{ attendance: Row[] }>(`/admin/team/attendance?date=${encodeURIComponent(date)}`)
      .then((d) => {
        if (!stale) setResult({ date, rows: d.attendance ?? [], error: "" });
      })
      .catch((err) => {
        if (!stale) setResult({ date, rows: [], error: err instanceof Error ? err.message : "Gagal memuat tim" });
      });
    return () => {
      stale = true;
    };
  }, [date]);

  const setParam = (key: string, value: string) => {
    const next = new URLSearchParams(params.toString());
    if (value) next.set(key, value);
    else next.delete(key);
    window.history.replaceState(null, "", `?${next}`);
  };

  const loading = result?.date !== date;
  const rows = loading ? [] : result.rows;
  const error = loading ? "" : result.error;
  const count = (...s: Status[]) => rows.filter((r) => s.includes(r.status)).length;
  const shown = rows
    .filter((r) => tab.key === "all" || r.status === tab.key)
    .sort((a, b) => ORDER.indexOf(a.status) - ORDER.indexOf(b.status) || a.user.name.localeCompare(b.user.name));
  const paged = usePaged(shown, `${date}|${tab.key}`);

  return (
    <>
      <ErrorBanner message={error} />

      <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
        <p className="text-sm font-semibold text-slate-700 dark:text-slate-200" aria-live="polite">
          {loading || error
            ? " "
            : `${count("in", "late", "out")} hadir · ${count("late")} telat · ${count("absent")} belum absen · ${count("leave")} cuti`}
        </p>
        <label className="flex items-center gap-2 text-sm text-slate-600 dark:text-slate-300">
          Tanggal
          <ShadcnInput type="date" value={date} onChange={(e) => setParam("date", e.target.value)} className={inputCls} />
        </label>
      </div>

      <Card>
        <div className="flex flex-wrap gap-1 border-b border-slate-100 px-6 pt-4 dark:border-slate-800">
          {TABS.map((t) => (
            <Button
              key={t.key}
              type="button"
              aria-pressed={tab.key === t.key}
              onClick={() => setParam("tab", t.key === "all" ? "" : t.key)}
              className={`rounded-t-lg border-b-2 px-4 py-2.5 text-sm font-semibold transition-colors ${
                tab.key === t.key
                  ? "border-indigo-600 text-indigo-700 dark:border-indigo-400 dark:text-indigo-400"
                  : "border-transparent text-slate-500 hover:text-slate-800 dark:text-slate-400 dark:hover:text-slate-200"
              }`}
            >
              {t.label}
            </Button>
          ))}
        </div>

        <div className="overflow-x-auto">
          {loading ? (
            <Spinner label="Memuat tim..." />
          ) : error ? (
            <p className="px-6 py-14 text-center text-sm text-slate-500 dark:text-slate-400">
              Data tim tidak bisa ditampilkan.
            </p>
          ) : shown.length === 0 ? (
            <p className="px-6 py-14 text-center text-sm text-slate-500 dark:text-slate-400">
              {rows.length === 0 ? TABS[0].empty : tab.empty}
            </p>
          ) : (
            <ShadcnTable className="w-full text-sm">
              <ShadcnTableHeader>
                <ShadcnTableRow className="border-b border-slate-100 text-left text-xs font-semibold uppercase tracking-wide text-slate-500 dark:border-slate-800 dark:text-slate-400">
                  <ShadcnTableHead className="px-6 py-3">Nama</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3">Status</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3">Jadwal</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3">Masuk / Keluar</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3">Selisih</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3">Lokasi masuk</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3 text-right">Aksi</ShadcnTableHead>
                </ShadcnTableRow>
              </ShadcnTableHeader>
              <ShadcnTableBody>
                {paged.rows.map((r, i) => {
                  const meta = STATUS_META[r.status];
                  const photo = mediaURL(r.check_in?.photo_url);
                  const pending = [r.check_in, r.check_out].some((a) => a?.approval_status === "pending");
                  const newGroup = i === 0 || needsAction(paged.rows[i - 1]) !== needsAction(r);
                  return (
                    <Fragment key={r.user.id}>
                      {newGroup && (
                        <ShadcnTableRow className="bg-slate-50 dark:bg-slate-800/60">
                          <ShadcnTableHead colSpan={7} className="px-6 py-2 text-left text-xs font-semibold text-slate-600 dark:text-slate-300">
                            {needsAction(r) ? "Perlu tindakan" : "Lainnya"}
                          </ShadcnTableHead>
                        </ShadcnTableRow>
                      )}
                      <ShadcnTableRow className="border-b border-slate-50 dark:border-slate-800">
                        <ShadcnTableCell className="px-6 py-3">
                          <div className="flex items-center gap-3">
                            <Avatar name={r.user.name} src={r.user.avatar_url} size="h-9 w-9 text-xs" />
                            <div>
                              <div className="font-medium text-slate-900 dark:text-slate-100">{r.user.name}</div>
                              <div className="text-xs text-slate-500 dark:text-slate-400">{r.user.position || r.user.email}</div>
                            </div>
                          </div>
                        </ShadcnTableCell>
                        <ShadcnTableCell className="px-6 py-3 whitespace-nowrap">
                          <Pill className={meta.cls}>{meta.label}</Pill>
                        </ShadcnTableCell>
                        <ShadcnTableCell className="px-6 py-3 text-slate-600 dark:text-slate-300">{time(r.scheduled_start)}</ShadcnTableCell>
                        <ShadcnTableCell className="px-6 py-3 whitespace-nowrap text-slate-600 dark:text-slate-300">
                          {time(r.check_in?.occurred_at)} / {time(r.check_out?.occurred_at)}
                        </ShadcnTableCell>
                        <ShadcnTableCell className="px-6 py-3 whitespace-nowrap">
                          <Delta row={r} />
                        </ShadcnTableCell>
                        <ShadcnTableCell className="max-w-64 px-6 py-3 text-xs text-slate-600 dark:text-slate-300">
                          {r.check_in?.address || "—"}
                        </ShadcnTableCell>
                        <ShadcnTableCell className="px-6 py-3">
                          <div className="flex justify-end gap-3 whitespace-nowrap">
                            {pending && (
                              <Link href="/approval" className={linkCls}>
                                Tinjau approval
                              </Link>
                            )}
                            {canViewReports && (
                              <Link href={`/laporan/pegawai/${r.user.id}`} className={linkCls}>
                                Ringkasan
                              </Link>
                            )}
                            {photo && (
                              <a href={photo} target="_blank" rel="noreferrer" className={linkCls}>
                                Foto
                              </a>
                            )}
                            <a href={`mailto:${r.user.email}`} className={linkCls}>
                              Email
                            </a>
                          </div>
                        </ShadcnTableCell>
                      </ShadcnTableRow>
                    </Fragment>
                  );
                })}
              </ShadcnTableBody>
            </ShadcnTable>
          )}
        </div>
        {!loading && !error && <Pagination {...paged.pager} />}
      </Card>
    </>
  );
}

export default function TeamPage() {
  return (
    <AdminShell title="Tim Saya" subtitle="Kehadiran anggota tim per tanggal">
      <Suspense fallback={<Spinner label="Memuat tim..." />}>
        <TeamView />
      </Suspense>
    </AdminShell>
  );
}
