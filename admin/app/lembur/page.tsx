"use client";

import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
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
  pending: "bg-warning/10 text-warning  ",
  approved: "bg-success/10 text-success  ",
  rejected: "bg-destructive/10 text-destructive  ",
  cancelled: "bg-muted text-muted-foreground  ",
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

      <Tabs value={tab} onValueChange={(v) => setTab(v as Tab)} className="gap-5">
        <div className="max-w-full overflow-x-auto">
          <TabsList>
            {TABS.map((t) => (
              <TabsTrigger key={t.key} value={t.key} className="px-3">
                {t.label}
              </TabsTrigger>
            ))}
          </TabsList>
        </div>
        <TabsContent value={tab}>

      <Card>
        {loading ? (
          <Spinner />
        ) : items.length === 0 ? (
          <p className="py-8 text-center text-sm text-muted-foreground">Belum ada pengajuan lembur.</p>
        ) : (
          <div className="divide-y divide-border ">
            {paged.rows.map((o) => (
              <div key={o.id} className="flex flex-col gap-3 px-4 py-4 sm:px-6 sm:flex-row sm:items-center sm:justify-between">
                <div className="min-w-0 flex-1 break-words">
                  <p className="truncate text-sm font-semibold text-foreground ">
                    {o.user_name || o.user_email || o.user_id}
                  </p>
                  <p className="text-xs text-muted-foreground ">
                    {o.work_date} · {formatClock(o.start_at)}–{formatClock(o.end_at)} · {formatMinutes(o.minutes)}
                  </p>
                  {o.reason ? (
                    <p className="mt-1 text-xs text-muted-foreground ">“{o.reason}”</p>
                  ) : null}
                  {o.status === "rejected" && o.rejection_reason ? (
                    <p className="mt-1 text-xs text-destructive">Alasan ditolak: {o.rejection_reason}</p>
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
                          className="rounded-lg bg-success px-3 py-1.5 text-xs font-semibold text-success-foreground hover:bg-success/90 disabled:opacity-50"
                        >
                          Setujui
                        </Button>
                        <Button
                          disabled={busy === o.id}
                          onClick={(event) => {
                            dialogFocus.rememberTrigger(event);
                            void decide(o.id, "reject");
                          }}
                          className="rounded-lg bg-destructive px-3 py-1.5 text-xs font-semibold text-destructive-foreground hover:bg-destructive/90 disabled:opacity-50"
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
        </TabsContent>
      </Tabs>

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
