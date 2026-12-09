"use client";

import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";

/* Halaman Lembur (modul overtime): daftar klaim lembur dengan tab status,
 * aksi Setujui / Tolak (alasan wajib). Akses: supervisor/HR/super_admin.
 * Menit yang disetujui inilah yang nanti dikalikan tarif oleh modul payroll. */

import { useCallback, useEffect, useState } from "react";
import { api } from "@/lib/api";
import AdminShell from "@/components/admin-shell";
import { Card, ErrorBanner, Pill, Spinner } from "@/components/ui";
import { Pagination, usePaged } from "@/components/pagination";
import { useDialogReturnFocus } from "@/components/use-dialog-return-focus";

type Overtime = {
  id: string;
  user_id: string;
  user_name?: string;
  user_email?: string;
  work_date: string;
  start_at: string;
  end_at: string;
  minutes: number;
  reason?: string;
  status: "pending" | "approved" | "rejected" | "cancelled";
  approved_by?: string;
  rejection_reason?: string;
};

type Tab = "pending" | "all" | "approved" | "rejected";

const TABS: { key: Tab; label: string }[] = [
  { key: "pending", label: "Menunggu" },
  { key: "all", label: "Semua" },
  { key: "approved", label: "Disetujui" },
  { key: "rejected", label: "Ditolak" },
];

const STATUS_CLS: Record<string, string> = {
  pending: "bg-amber-100 text-amber-700 dark:bg-amber-500/15 dark:text-amber-400",
  approved: "bg-emerald-100 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-400",
  rejected: "bg-rose-100 text-rose-700 dark:bg-rose-500/15 dark:text-rose-400",
  cancelled: "bg-slate-100 text-slate-600 dark:bg-slate-700 dark:text-slate-300",
};

const STATUS_LABEL: Record<string, string> = {
  pending: "Menunggu",
  approved: "Disetujui",
  rejected: "Ditolak",
  cancelled: "Dibatalkan",
};

function formatMinutes(m: number) {
  const h = Math.floor(m / 60);
  const rest = m % 60;
  return h > 0 ? `${h}j ${rest}m` : `${rest}m`;
}

function formatClock(iso: string) {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "-";
  return d.toLocaleTimeString("id-ID", { hour: "2-digit", minute: "2-digit" });
}

export default function LemburPage() {
  const [tab, setTab] = useState<Tab>("pending");
  const [items, setItems] = useState<Overtime[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState<string | null>(null);
  const [rejectingId, setRejectingId] = useState<string | null>(null);
  const dialogFocus = useDialogReturnFocus();
  const [rejectReason, setRejectReason] = useState("");
  const [rejectError, setRejectError] = useState("");

  const paged = usePaged(items, tab);

  const load = useCallback(async (t: Tab) => {
    setLoading(true);
    setError("");
    try {
      const qs = t === "all" ? "" : `?status=${t}`;
      const res = await api<{ overtimes: Overtime[] }>(`/admin/overtime${qs}`);
      setItems(res.overtimes ?? []);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Gagal memuat data lembur");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- pemuatan data disengaja: effect memanggil loader yang menyalakan state loading.
    void load(tab);
  }, [tab, load]);

  async function submitDecision(id: string, action: "approve" | "reject", reason?: string) {
    setBusy(id);
    setError("");
    setRejectError("");
    try {
      await api(`/admin/overtime/${id}/${action}`, {
        method: "POST",
        body: action === "reject" ? JSON.stringify({ reason }) : undefined,
      });
      if (action === "reject") {
        setRejectingId(null);
        setRejectReason("");
      }
      await load(tab);
    } catch (e) {
      const message = e instanceof Error ? e.message : "Aksi gagal";
      if (action === "reject") setRejectError(message);
      else setError(message);
    } finally {
      setBusy(null);
    }
  }

  function decide(id: string, action: "approve" | "reject") {
    if (action === "reject") {
      setError("");
      setRejectError("");
      setRejectReason("");
      setRejectingId(id);
      return;
    }
    void submitDecision(id, action);
  }

  function submitRejection(e: React.FormEvent) {
    e.preventDefault();
    if (!rejectingId) return;
    const reason = rejectReason.trim();
    if (!reason) {
      setRejectError("Alasan penolakan wajib diisi");
      return;
    }
    void submitDecision(rejectingId, "reject", reason);
  }

  return (
    <AdminShell title="Lembur" subtitle="Klaim lembur kru & karyawan, disetujui supervisor/HR">
      <ErrorBanner message={error} />

      <div className="mb-5 flex flex-wrap gap-2">
        {TABS.map((t) => (
          <Button
            key={t.key}
            onClick={() => setTab(t.key)}
            className={`rounded-full px-4 py-1.5 text-sm font-medium transition ${
              tab === t.key
                ? "bg-indigo-600 text-white"
                : "bg-slate-100 text-slate-600 hover:bg-slate-200 dark:bg-slate-800 dark:text-slate-300 dark:hover:bg-slate-700"
            }`}
          >
            {t.label}
          </Button>
        ))}
      </div>

      <Card>
        {loading ? (
          <Spinner />
        ) : items.length === 0 ? (
          <p className="py-8 text-center text-sm text-slate-400">Belum ada pengajuan lembur.</p>
        ) : (
          <div className="divide-y divide-slate-100 dark:divide-slate-800">
            {paged.rows.map((o) => (
              <div key={o.id} className="flex flex-col gap-3 px-4 py-4 sm:px-6 sm:flex-row sm:items-center sm:justify-between">
                <div className="min-w-0 flex-1 break-words">
                  <p className="truncate text-sm font-semibold text-slate-800 dark:text-slate-100">
                    {o.user_name || o.user_email || o.user_id}
                  </p>
                  <p className="text-xs text-slate-500 dark:text-slate-400">
                    {o.work_date} · {formatClock(o.start_at)}–{formatClock(o.end_at)} · {formatMinutes(o.minutes)}
                  </p>
                  {o.reason ? (
                    <p className="mt-1 text-xs text-slate-500 dark:text-slate-400">“{o.reason}”</p>
                  ) : null}
                  {o.status === "rejected" && o.rejection_reason ? (
                    <p className="mt-1 text-xs text-rose-500">Alasan ditolak: {o.rejection_reason}</p>
                  ) : null}
                </div>

                <div className="flex shrink-0 flex-wrap items-center gap-2">
                  <div className="sm:w-24">
                    <Pill className={STATUS_CLS[o.status] ?? STATUS_CLS.cancelled}>
                      {STATUS_LABEL[o.status] ?? o.status}
                    </Pill>
                  </div>
                  {/* Lebar tetap di sm+ (juga saat kosong) agar status & tombol sejajar antar item. */}
                  <div className="flex gap-2 sm:w-36 sm:justify-end">
                    {o.status === "pending" ? (
                      <>
                        <Button
                          disabled={busy === o.id}
                          onClick={() => void decide(o.id, "approve")}
                          className="rounded-lg bg-emerald-600 px-3 py-1.5 text-xs font-semibold text-white hover:bg-emerald-700 disabled:opacity-50"
                        >
                          Setujui
                        </Button>
                        <Button
                          disabled={busy === o.id}
                          onClick={(event) => {
                            dialogFocus.rememberTrigger(event);
                            void decide(o.id, "reject");
                          }}
                          className="rounded-lg bg-rose-600 px-3 py-1.5 text-xs font-semibold text-white hover:bg-rose-700 disabled:opacity-50"
                        >
                          Tolak
                        </Button>
                      </>
                    ) : null}
                  </div>
                </div>
              </div>
            ))}
          </div>
        )}
        {!loading && <Pagination {...paged.pager} />}
      </Card>

      <Dialog
        open={rejectingId !== null}
        onOpenChange={(open) => {
          if (open || busy === rejectingId) return;
          setRejectingId(null);
          setRejectReason("");
          setRejectError("");
        }}
      >
        <DialogContent finalFocus={dialogFocus.finalFocus} showCloseButton={false} className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>Tolak Klaim Lembur</DialogTitle>
            <DialogDescription>Alasan penolakan wajib dicatat.</DialogDescription>
          </DialogHeader>
          <form onSubmit={submitRejection} className="space-y-4">
            <div className="space-y-2">
              <Label htmlFor="overtime-rejection-reason">Alasan penolakan</Label>
              <Textarea
                id="overtime-rejection-reason"
                rows={4}
                value={rejectReason}
                onChange={(e) => setRejectReason(e.target.value)}
                aria-invalid={Boolean(rejectError) || undefined}
                placeholder="Tulis alasan penolakan"
              />
            </div>
            {rejectError && <ErrorBanner message={rejectError} />}
            <DialogFooter>
              <Button
                type="button"
                variant="outline"
                disabled={busy === rejectingId}
                onClick={() => {
                  setRejectingId(null);
                  setRejectReason("");
                  setRejectError("");
                }}
              >
                Batal
              </Button>
              <Button type="submit" variant="destructive" disabled={busy === rejectingId}>
                {busy === rejectingId ? "Menyimpan..." : "Tolak"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </AdminShell>
  );
}
