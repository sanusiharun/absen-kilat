"use client";

import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { Label } from "@/components/ui/label";
import { Textarea as ShadcnTextarea } from "@/components/ui/textarea";

/* Halaman Cuti (modul leave): daftar pengajuan cuti dengan tab status,
 * aksi Setujui / Tolak (alasan wajib saat menolak). Akses: supervisor/HR/super_admin. */

import { useCallback, useEffect, useState } from "react";
import { api } from "@/lib/api";
import { formatDate } from "@/lib/format";
import { leavePeriod, type LeavePeriod } from "@/lib/leave-period";
import AdminShell from "@/components/admin-shell";
import { Icon } from "@/components/icons";
import { Card, ErrorBanner, Pill, Spinner } from "@/components/ui";
import { Pagination, usePaged } from "@/components/pagination";
import { useDialogReturnFocus } from "@/components/use-dialog-return-focus";

type Leave = {
  id: string;
  user_id: string;
  user_name?: string;
  user_email?: string;
  leave_type: string;
  start_date: string;
  end_date: string;
  total_days: number;
  reason?: string;
  status: "pending" | "approved" | "rejected" | "cancelled";
  approved_by?: string;
  approved_at?: string;
  rejection_reason?: string;
  attachment_url?: string;
  created_at: string;
};

type Tab = "pending" | "all" | "approved" | "rejected";

const TABS: { key: Tab; label: string }[] = [
  { key: "pending", label: "Menunggu" },
  { key: "all", label: "Semua" },
  { key: "approved", label: "Disetujui" },
  { key: "rejected", label: "Ditolak" },
];

const TYPE_META: Record<string, { label: string; cls: string }> = {
  annual: { label: "Cuti Tahunan", cls: "bg-indigo-100 text-indigo-700 dark:bg-indigo-500/15 dark:text-indigo-400" },
  sick: { label: "Sakit", cls: "bg-amber-100 text-amber-700 dark:bg-amber-500/15 dark:text-amber-400" },
  emergency: { label: "Darurat", cls: "bg-rose-100 text-rose-700 dark:bg-rose-500/15 dark:text-rose-400" },
  maternity: { label: "Melahirkan", cls: "bg-pink-100 text-pink-700 dark:bg-pink-500/15 dark:text-pink-400" },
  paternity: { label: "Ayah", cls: "bg-sky-100 text-sky-700 dark:bg-sky-500/15 dark:text-sky-400" },
};

const STATUS_META: Record<Leave["status"], { label: string; cls: string }> = {
  pending: { label: "Menunggu", cls: "bg-orange-100 text-orange-700 dark:bg-orange-500/15 dark:text-orange-400" },
  approved: { label: "Disetujui", cls: "bg-emerald-100 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-400" },
  rejected: { label: "Ditolak", cls: "bg-red-100 text-red-700 dark:bg-red-500/15 dark:text-red-400" },
  cancelled: { label: "Dibatalkan", cls: "bg-slate-200 text-slate-600 dark:bg-slate-700 dark:text-slate-300" },
};

const PERIOD_META: Record<LeavePeriod, { label: string; cls: string }> = {
  upcoming: { label: "Akan datang", cls: "bg-sky-100 text-sky-700 dark:bg-sky-500/15 dark:text-sky-400" },
  ongoing: { label: "Sedang berjalan", cls: "bg-teal-100 text-teal-700 dark:bg-teal-500/15 dark:text-teal-400" },
  past: { label: "Sudah lewat", cls: "bg-slate-200 text-slate-600 dark:bg-slate-700 dark:text-slate-300" },
};

function typeMeta(code: string) {
  return TYPE_META[code] ?? { label: code, cls: "bg-slate-200 text-slate-600 dark:bg-slate-700 dark:text-slate-300" };
}

function formatDateRange(a: string, b: string): string {
  // "T00:00:00" membuat tanggal dibaca sebagai waktu lokal, bukan UTC.
  const from = formatDate(`${a}T00:00:00`);
  return a === b ? from : `${from} s.d. ${formatDate(`${b}T00:00:00`)}`;
}

export default function CutiPage() {
  const [tab, setTab] = useState<Tab>("pending");
  const [leaves, setLeaves] = useState<Leave[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [acting, setActing] = useState<string | null>(null);
  const [rejectId, setRejectId] = useState<string | null>(null);
  const dialogFocus = useDialogReturnFocus();
  const [rejectReason, setRejectReason] = useState("");

  const paged = usePaged(leaves, tab);

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const path =
        tab === "pending" ? "/admin/leave/pending" : tab === "all" ? "/admin/leave" : `/admin/leave?status=${tab}`;
      const d = await api<{ leaves: Leave[] }>(path);
      setLeaves(d.leaves);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Gagal memuat data cuti");
    } finally {
      setLoading(false);
    }
  }, [tab]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- pemuatan data disengaja: effect memanggil loader yang menyalakan state loading.
    load();
  }, [load]);

  const approve = async (id: string) => {
    setActing(id);
    setError("");
    try {
      await api(`/admin/leave/${id}/approve`, { method: "POST" });
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Gagal menyetujui");
    } finally {
      setActing(null);
    }
  };

  const openReject = (id: string, event: React.MouseEvent<HTMLButtonElement>) => {
    dialogFocus.rememberTrigger(event);
    setRejectId(id);
    setRejectReason("");
  };

  const submitReject = async () => {
    if (!rejectId) return;
    if (!rejectReason.trim()) {
      setError("Alasan penolakan wajib diisi");
      return;
    }
    setActing(rejectId);
    setError("");
    try {
      await api(`/admin/leave/${rejectId}/reject`, {
        method: "POST",
        body: JSON.stringify({ reason: rejectReason.trim() }),
      });
      setRejectId(null);
      setRejectReason("");
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Gagal menolak");
    } finally {
      setActing(null);
    }
  };

  const pendingCount = tab === "pending" ? leaves.length : undefined;

  return (
    <AdminShell
      title="Cuti"
      subtitle="Persetujuan pengajuan cuti karyawan"
      actions={
        <Button
          type="button"
          onClick={load}
          className="inline-flex items-center gap-2 rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm font-medium text-slate-600 transition-colors hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-300 dark:hover:bg-slate-700"
        >
          <Icon name="plus" className="h-4 w-4" />
          Muat ulang
        </Button>
      }
    >
      {/* Tabs */}
      <div className="mb-5 flex flex-wrap gap-2">
        {TABS.map((t) => {
          const active = t.key === tab;
          return (
            <Button
              key={t.key}
              type="button"
              onClick={() => setTab(t.key)}
              className={`rounded-lg px-4 py-2 text-sm font-semibold transition-colors ${
                active
                  ? "bg-indigo-600 text-white shadow-sm"
                  : "bg-white text-slate-600 ring-1 ring-slate-200 hover:bg-slate-50 dark:bg-slate-900 dark:text-slate-300 dark:ring-slate-800 dark:hover:bg-slate-800"
              }`}
            >
              {t.label}
              {t.key === "pending" && pendingCount ? (
                <span className="ml-2 rounded-full bg-orange-500 px-1.5 py-0.5 text-[11px] font-bold text-white">
                  {pendingCount}
                </span>
              ) : null}
            </Button>
          );
        })}
      </div>

      {error ? <ErrorBanner message={error} /> : null}

      {loading ? (
        <Spinner label="Memuat pengajuan cuti..." />
      ) : leaves.length === 0 ? (
        <Card className="py-14 text-center">
          <div className="mx-auto mb-4 flex h-14 w-14 items-center justify-center rounded-2xl bg-slate-100 text-slate-400 dark:bg-slate-800">
            <Icon name="calendar" className="h-7 w-7" />
          </div>
          <p className="text-sm font-medium text-slate-500 dark:text-slate-400">
            Tidak ada pengajuan cuti pada tab ini.
          </p>
        </Card>
      ) : (
        <div className="grid gap-4">
          {paged.rows.map((l) => {
            const tm = typeMeta(l.leave_type);
            const sm = STATUS_META[l.status];
            const period = leavePeriod(l.start_date, l.end_date);
            const pm = PERIOD_META[period];
            const stale = period === "past" && l.status === "pending";
            return (
              <Card key={l.id} className={`p-5 ${stale ? "border-2 border-amber-500" : ""}`}>
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-2">
                      <Pill className={tm.cls}>{tm.label}</Pill>
                      <Pill className={sm.cls}>{sm.label}</Pill>
                      <Pill className={pm.cls}>{pm.label}</Pill>
                      <span className="text-sm font-semibold text-slate-700 dark:text-slate-200">
                        {l.total_days} hari
                      </span>
                    </div>
                    <div className="mt-2 text-sm font-semibold text-slate-900 dark:text-slate-100">
                      {l.user_name || l.user_email || "Tanpa nama"}
                    </div>
                    {l.user_name && l.user_email ? (
                      <div className="text-xs text-slate-500 dark:text-slate-400">{l.user_email}</div>
                    ) : null}
                    <div className="text-xs text-slate-500 dark:text-slate-400">
                      {formatDateRange(l.start_date, l.end_date)}
                    </div>
                  </div>
                  <div className="text-right text-xs text-slate-400">
                    Diajukan {formatDate(l.created_at)}
                  </div>
                </div>

                {stale ? (
                  <p className="mt-3 rounded-lg bg-amber-100 px-3 py-2 text-sm font-semibold text-amber-800 dark:bg-amber-500/15 dark:text-amber-300">
                    Usang: tanggal cuti sudah lewat, tetapi pengajuan masih menunggu persetujuan.
                  </p>
                ) : null}

                {l.reason ? (
                  <p className="mt-3 rounded-lg bg-slate-50 px-3 py-2 text-sm text-slate-600 dark:bg-slate-800/60 dark:text-slate-300">
                    {l.reason}
                  </p>
                ) : null}

                {l.attachment_url ? (
                  <a
                    href={l.attachment_url}
                    target="_blank"
                    rel="noreferrer"
                    className="mt-2 inline-flex items-center gap-1 text-xs font-medium text-indigo-600 hover:underline dark:text-indigo-400"
                  >
                    <Icon name="plus" className="h-3.5 w-3.5" /> Lihat lampiran
                  </a>
                ) : null}

                {l.status === "rejected" && l.rejection_reason ? (
                  <p className="mt-2 text-xs text-red-600 dark:text-red-400">
                    Alasan tolak: {l.rejection_reason}
                  </p>
                ) : null}

                {l.status === "pending" ? (
                  <div className="mt-4 flex flex-wrap gap-2">
                    <Button
                      type="button"
                      disabled={acting === l.id}
                      onClick={() => approve(l.id)}
                      className="inline-flex items-center gap-1.5 rounded-lg bg-emerald-600 px-4 py-2 text-sm font-semibold text-white shadow-sm transition-colors hover:bg-emerald-700 disabled:opacity-60"
                    >
                      <Icon name="check" className="h-4 w-4" />
                      Setujui
                    </Button>
                    <Button
                      type="button"
                      disabled={acting === l.id}
                      onClick={(event) => openReject(l.id, event)}
                      className="inline-flex items-center gap-1.5 rounded-lg bg-red-600 px-4 py-2 text-sm font-semibold text-white shadow-sm transition-colors hover:bg-red-700 disabled:opacity-60"
                    >
                      <Icon name="x" className="h-4 w-4" />
                      Tolak
                    </Button>
                  </div>
                ) : null}
              </Card>
            );
          })}
          <Card>
            <Pagination {...paged.pager} />
          </Card>
        </div>
      )}

      {/* Modal tolak */}
      {rejectId ? (
        <Dialog open onOpenChange={(open) => { if (!open) setRejectId(null); }}>
          <DialogContent finalFocus={dialogFocus.finalFocus} showCloseButton={false} className="gap-0 rounded-2xl p-6 shadow-xl sm:max-w-md">
            <DialogTitle className="text-base font-bold text-foreground">Tolak Pengajuan Cuti</DialogTitle>
            <DialogDescription className="mt-1 text-sm">
              Berikan alasan penolakan (wajib).
            </DialogDescription>
            <div className="mt-3 space-y-2">
              <Label htmlFor="leave-reject-reason">Alasan penolakan (wajib)</Label>
              <ShadcnTextarea
                id="leave-reject-reason"
                value={rejectReason}
                onChange={(e) => setRejectReason(e.target.value)}
                rows={3}
                className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm text-slate-900 outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-100"
                placeholder="Mis. Kuota tidak cukup / tanggal bentrok dengan proyek"
              />
            </div>
            <div className="mt-4 flex justify-end gap-2">
              <Button
                type="button"
                onClick={() => setRejectId(null)}
                variant="outline"
                className="rounded-lg px-4 py-2 text-sm font-medium"
              >
                Batal
              </Button>
              <Button
                type="button"
                onClick={submitReject}
                disabled={acting === rejectId}
                variant="destructive"
                className="rounded-lg px-4 py-2 text-sm font-semibold disabled:opacity-60"
              >
                Tolak
              </Button>
            </div>
          </DialogContent>
        </Dialog>
      ) : null}
    </AdminShell>
  );
}
