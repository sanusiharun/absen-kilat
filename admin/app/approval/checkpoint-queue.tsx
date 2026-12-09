"use client";

import { Button } from "@/components/ui/button";
import { Textarea as ShadcnTextarea } from "@/components/ui/textarea";

/* Antrean pengajuan checkpoint ("lupa absen") yang menunggu keputusan.
 * Cakupan baris (tim sendiri vs semua) ditentukan server. */

import { useCallback, useEffect, useState } from "react";
import { api } from "@/lib/api";
import { Card, ErrorBanner, Spinner, SuccessBanner, inputCls } from "@/components/ui";
import { Pagination, usePaged } from "@/components/pagination";
import { formatDate, formatTimeOnly } from "@/lib/format";

type Checkpoint = {
  id: string;
  user_name?: string;
  date: string;
  check_in_at?: string;
  check_out_at?: string;
  reason: string;
};

const time = (iso?: string) => (iso ? formatTimeOnly(iso) : "—");

export default function CheckpointQueue() {
  const [rows, setRows] = useState<Checkpoint[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [success, setSuccess] = useState("");
  const [rejectId, setRejectId] = useState("");
  const [reason, setReason] = useState("");
  const [rejectError, setRejectError] = useState("");
  const [acting, setActing] = useState(false);
  const [approvingId, setApprovingId] = useState("");

  const paged = usePaged(rows);

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const d = await api<{ checkpoints: Checkpoint[] }>("/admin/checkpoints?status=pending");
      setRows(d.checkpoints || []);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal memuat antrean checkpoint");
      setRows([]);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- pemuatan data disengaja: effect memanggil loader yang menyalakan state loading.
    load();
  }, [load]);

  async function doApprove(id: string) {
    setApprovingId(id);
    setError("");
    setSuccess("");
    try {
      await api(`/admin/checkpoints/${id}`, {
        method: "POST",
        body: JSON.stringify({ action: "approve" }),
      });
      setSuccess("Pengajuan checkpoint disetujui");
      load();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal menyetujui pengajuan");
    } finally {
      setApprovingId("");
    }
  }

  function openReject(id: string) {
    setRejectId(id);
    setReason("");
    setRejectError("");
    setSuccess("");
  }

  async function submitReject(e: React.FormEvent) {
    e.preventDefault();
    if (!reason.trim()) {
      setRejectError("Alasan wajib diisi untuk menolak pengajuan");
      return;
    }
    setActing(true);
    setRejectError("");
    try {
      await api(`/admin/checkpoints/${rejectId}`, {
        method: "POST",
        body: JSON.stringify({ action: "reject", reason: reason.trim() }),
      });
      setSuccess("Pengajuan checkpoint ditolak");
      setRejectId("");
      load();
    } catch (err) {
      setRejectError(err instanceof Error ? err.message : "Gagal menolak pengajuan");
    } finally {
      setActing(false);
    }
  }

  return (
    <>
      <ErrorBanner message={error} />
      <SuccessBanner message={success} />
      <Card>
        {loading ? (
          <Spinner label="Memuat antrean checkpoint..." />
        ) : rows.length === 0 ? (
          !error && (
            <p className="px-6 py-14 text-center text-sm text-slate-500 dark:text-slate-400">
              Tidak ada pengajuan checkpoint yang menunggu.
            </p>
          )
        ) : (
          <ul className="divide-y divide-slate-100 dark:divide-slate-800">
            {paged.rows.map((c) => (
              <li key={c.id} className="px-6 py-4 text-sm">
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="min-w-0">
                    <p className="font-medium text-slate-900 dark:text-slate-100">{c.user_name || "—"}</p>
                    <p className="text-slate-600 dark:text-slate-300">
                      {formatDate(c.date)} · Masuk {time(c.check_in_at)} · Keluar {time(c.check_out_at)}
                    </p>
                    <p className="mt-1 break-words text-slate-500 dark:text-slate-400">Alasan: {c.reason}</p>
                  </div>
                  <div className="flex gap-2">
                    <Button
                      type="button"
                      disabled={approvingId === c.id}
                      onClick={() => doApprove(c.id)}
                      className="rounded-lg bg-emerald-600 px-3 py-1.5 text-xs font-semibold text-white disabled:cursor-not-allowed disabled:opacity-50"
                    >
                      {approvingId === c.id ? "Menyimpan..." : "Setujui"}
                    </Button>
                    <Button
                      type="button"
                      disabled={acting}
                      onClick={() => openReject(c.id)}
                      className="rounded-lg border border-red-200 px-3 py-1.5 text-xs font-semibold text-red-600 hover:bg-red-50 disabled:opacity-50 dark:border-red-900/60 dark:text-red-400 dark:hover:bg-red-950/40"
                    >
                      Tolak
                    </Button>
                  </div>
                </div>
                {rejectId === c.id && (
                  <form onSubmit={submitReject} className="mt-3 space-y-2">
                    <ShadcnTextarea
                      aria-label="Alasan penolakan"
                      placeholder="Alasan penolakan (wajib)"
                      rows={3}
                      required
                      autoFocus
                      value={reason}
                      onChange={(e) => setReason(e.target.value)}
                      className={inputCls}
                    />
                    {rejectError && <p className="font-medium text-red-600 dark:text-red-400">{rejectError}</p>}
                    <div className="flex justify-end gap-2">
                      <Button
                        type="button"
                        onClick={() => setRejectId("")}
                        className="rounded-lg border border-slate-300 px-3 py-1.5 text-xs font-medium text-slate-600 dark:border-slate-700 dark:text-slate-300"
                      >
                        Batal
                      </Button>
                      <Button
                        type="submit"
                        disabled={acting}
                        className="rounded-lg bg-red-600 px-3 py-1.5 text-xs font-semibold text-white hover:bg-red-700 disabled:opacity-60"
                      >
                        {acting ? "Menyimpan..." : "Tolak Pengajuan"}
                      </Button>
                    </div>
                  </form>
                )}
              </li>
            ))}
          </ul>
        )}
        {!loading && <Pagination {...paged.pager} />}
      </Card>
    </>
  );
}
