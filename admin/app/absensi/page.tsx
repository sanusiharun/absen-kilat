"use client";

import { Button } from "@/components/ui/button";
import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from "@/components/ui/alert-dialog";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { Input as ShadcnInput } from "@/components/ui/input";
import { Textarea as ShadcnTextarea } from "@/components/ui/textarea";
import { Table as ShadcnTable, TableBody as ShadcnTableBody, TableCell as ShadcnTableCell, TableHead as ShadcnTableHead, TableHeader as ShadcnTableHeader, TableRow as ShadcnTableRow } from "@/components/ui/table";

import { useCallback, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { api, clearToken, getToken } from "@/lib/api";
import AdminShell from "@/components/admin-shell";
import { Icon } from "@/components/icons";
import { Avatar, Card, CardHeader, ErrorBanner, Pill, Spinner } from "@/components/ui";
import { Pagination } from "@/components/pagination";
import { useDialogReturnFocus } from "@/components/use-dialog-return-focus";
import { DatePicker, Select, TimeInput } from "@/components/fields";
import { formatDateTime } from "@/lib/format";
import { EMPTY_FILTERS, attendanceQuery, invalidRange } from "@/lib/attendance-query";
import { clampPage } from "@/lib/pagination";

type AdminAttendance = {
  id: string;
  user_id: string;
  user_name: string;
  user_email: string;
  type: "check_in" | "check_out";
  status: "on_time" | "late";
  approval_status: "pending" | "approved" | "rejected";
  source?: string;
  photo_url?: string;
  address?: string;
  latitude?: number | null;
  longitude?: number | null;
  device?: string;
  ip_address?: string;
  distance_m?: number | null;
  occurred_at: string;
};

type OverrideForm = {
  type: "check_in" | "check_out";
  status: "on_time" | "late";
  approval_status: "pending" | "approved" | "rejected";
  occurred_at: string; // nilai datetime-local
  reason: string;
};

const APPROVAL_META: Record<AdminAttendance["approval_status"], { label: string; cls: string }> = {
  pending: { label: "Menunggu", cls: "bg-warning/10 text-warning  " },
  approved: { label: "Disetujui", cls: "bg-success/10 text-success  " },
  rejected: { label: "Ditolak", cls: "bg-destructive/10 text-destructive  " },
};

const SOURCE_META: Record<string, { label: string; cls: string }> = {
  qr: { label: "QR", cls: "bg-info/10 text-info  " },
  manual: { label: "Manual", cls: "bg-secondary text-muted-foreground  " },
  checkpoint: { label: "Checkpoint", cls: "bg-warning/10 text-warning  " },
  app: { label: "Aplikasi", cls: "bg-muted text-muted-foreground  " },
};

const secondaryBtnCls =
  "rounded-lg border border-border px-4 py-2 text-sm font-medium text-muted-foreground transition-colors hover:bg-muted disabled:cursor-not-allowed disabled:opacity-50   ";

// ISO -> nilai untuk input datetime-local (zona lokal)
function toLocalInput(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

// nilai datetime-local -> ISO (UTC)
function fromLocalInput(v: string): string {
  const d = new Date(v);
  return Number.isNaN(d.getTime()) ? "" : d.toISOString();
}

export default function AbsensiPage() {
  const router = useRouter();
  const [rows, setRows] = useState<AdminAttendance[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [success, setSuccess] = useState("");

  // draft = isi form; query = filter yang sudah diterapkan lewat Cari/Enter.
  const [draft, setDraft] = useState(EMPTY_FILTERS);
  const [query, setQuery] = useState({ filters: EMPTY_FILTERS, page: 0 });
  const rangeError = invalidRange(draft);

  // Override modal
  const [overrideRow, setOverrideRow] = useState<AdminAttendance | null>(null);
  const [ovForm, setOvForm] = useState<OverrideForm | null>(null);
  const [ovError, setOvError] = useState("");
  const [ovSaving, setOvSaving] = useState(false);

  const load = useCallback(async () => {
    if (!getToken()) {
      router.replace("/login");
      return;
    }
    setLoading(true);
    setError("");
    try {
      const d = await api<{ attendances: AdminAttendance[]; total: number }>(
        `/admin/attendance?${attendanceQuery(query.filters, query.page)}`,
      );
      // Halaman bisa jadi kosong setelah override mengeluarkan baris dari filter.
      if (d.attendances.length === 0 && d.total > 0 && query.page > 0) {
        setQuery({ ...query, page: clampPage(query.page, d.total) });
        return;
      }
      setRows(d.attendances);
      setTotal(d.total);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal memuat absensi");
      // Jangan tampilkan baris lama di bawah filter/halaman yang baru.
      setRows([]);
      setTotal(0);
      if (err instanceof Error && err.message.includes("401")) {
        clearToken();
        router.replace("/login");
      }
    } finally {
      setLoading(false);
    }
  }, [router, query]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- pemuatan data disengaja: effect memanggil loader yang menyalakan state loading.
    load();
  }, [load]);

  // Objek query baru selalu memuat ulang, walau filternya sama.
  function applyFilters(e: React.FormEvent) {
    e.preventDefault();
    if (rangeError) return;
    setSuccess("");
    setQuery({ filters: draft, page: 0 });
  }

  function resetFilters() {
    setDraft(EMPTY_FILTERS);
    setSuccess("");
    setQuery({ filters: EMPTY_FILTERS, page: 0 });
  }

  const [reminding, setReminding] = useState(false);
  const dialogFocus = useDialogReturnFocus();
  const [reminderOpen, setReminderOpen] = useState(false);

  async function remindNotCheckedIn() {
    setReminderOpen(false);
    setReminding(true);
    setError("");
    setSuccess("");
    try {
      const d = await api<{ sent: number }>("/admin/attendance/remind", { method: "POST" });
      setSuccess(`${d.sent} pengingat terkirim`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal mengirim pengingat");
    } finally {
      setReminding(false);
    }
  }

  function openOverride(a: AdminAttendance, event: React.MouseEvent<HTMLButtonElement>) {
    dialogFocus.rememberTrigger(event);
    setOvError("");
    setOvForm({
      type: a.type,
      status: a.status,
      approval_status: a.approval_status || "pending",
      occurred_at: toLocalInput(a.occurred_at),
      reason: "",
    });
    setOverrideRow(a);
  }

  async function submitOverride(e: React.FormEvent) {
    e.preventDefault();
    if (!overrideRow || !ovForm) return;
    setOvError("");
    if (!ovForm.reason.trim()) {
      setOvError("Alasan wajib diisi");
      return;
    }
    setOvSaving(true);
    try {
      await api(`/admin/attendance/${overrideRow.id}`, {
        method: "PATCH",
        body: JSON.stringify({
          type: ovForm.type,
          status: ovForm.status,
          approval_status: ovForm.approval_status,
          occurred_at: fromLocalInput(ovForm.occurred_at),
          reason: ovForm.reason.trim(),
        }),
      });
      setSuccess("Override absensi berhasil disimpan");
      setOverrideRow(null);
      setOvForm(null);
      load();
    } catch (err) {
      const msg = err instanceof Error ? err.message : "Gagal menyimpan override";
      setOvError(msg.includes("VALIDATION") || msg.includes("alasan") ? "Alasan wajib diisi" : msg);
    } finally {
      setOvSaving(false);
    }
  }

  return (
    <AdminShell title="Absensi" subtitle="Riwayat seluruh absensi karyawan">
      <ErrorBanner message={error} />
      {success && (
        <div className="mb-6 rounded-xl border border-success/30 bg-success/10 px-4 py-3 text-sm font-medium text-success   ">
          {success}
        </div>
      )}

      <Card>
        <CardHeader
          title="Riwayat Absensi"
          subtitle={`${total} catatan ditemukan`}
          right={
            <Button
              type="button"
              onClick={(event) => {
                dialogFocus.rememberTrigger(event);
                setReminderOpen(true);
              }}
              disabled={reminding}
              className="rounded-lg bg-primary px-4 py-2 text-sm font-semibold text-white shadow-sm transition-colors hover:bg-primary/90 disabled:cursor-not-allowed disabled:opacity-60"
            >
              {reminding ? "Mengirim..." : "Ingatkan yang belum absen"}
            </Button>
          }
        />

        {/* Filters */}
        <form
          onSubmit={applyFilters}
          className="grid grid-cols-1 items-end gap-3 border-b border-border px-6 py-4 min-[400px]:grid-cols-2 sm:flex sm:flex-wrap "
        >
          <div>
            <label htmlFor="f-from" className="mb-1 block text-[11px] font-semibold uppercase tracking-wide text-muted-foreground ">
              Dari
            </label>
            <DatePicker id="f-from" value={draft.from} onValueChange={(v) => setDraft({ ...draft, from: v })} max={draft.to || undefined} invalid={rangeError} clearable className="sm:w-40" />
          </div>
          <div>
            <label htmlFor="f-to" className="mb-1 block text-[11px] font-semibold uppercase tracking-wide text-muted-foreground ">
              Sampai
            </label>
            <DatePicker id="f-to" value={draft.to} onValueChange={(v) => setDraft({ ...draft, to: v })} min={draft.from || undefined} invalid={rangeError} clearable className="sm:w-40" />
          </div>
          <div>
            <label htmlFor="f-status" className="mb-1 block text-[11px] font-semibold uppercase tracking-wide text-muted-foreground ">
              Status
            </label>
            <Select
              id="f-status"
              value={draft.status}
              onValueChange={(v) => setDraft({ ...draft, status: v })}
              className="sm:w-40"
              options={[
                { value: "", label: "Semua Status" },
                { value: "on_time", label: "Tepat Waktu" },
                { value: "late", label: "Terlambat" },
              ]}
            />
          </div>
          <div>
            <label htmlFor="f-type" className="mb-1 block text-[11px] font-semibold uppercase tracking-wide text-muted-foreground ">
              Tipe
            </label>
            <Select
              id="f-type"
              value={draft.type}
              onValueChange={(v) => setDraft({ ...draft, type: v })}
              className="sm:w-40"
              options={[
                { value: "", label: "Semua Tipe" },
                { value: "check_in", label: "Masuk" },
                { value: "check_out", label: "Keluar" },
              ]}
            />
          </div>
          <div>
            <label htmlFor="f-approval" className="mb-1 block text-[11px] font-semibold uppercase tracking-wide text-muted-foreground ">
              Approval
            </label>
            <Select
              id="f-approval"
              value={draft.approval}
              onValueChange={(v) => setDraft({ ...draft, approval: v })}
              className="sm:w-40"
              options={[
                { value: "", label: "Semua Approval" },
                { value: "pending", label: "Menunggu" },
                { value: "approved", label: "Disetujui" },
                { value: "rejected", label: "Ditolak" },
              ]}
            />
          </div>
          <div className="relative min-[400px]:col-span-2 sm:min-w-[200px] sm:max-w-xs sm:flex-1">
            <Icon
              name="search"
              className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground"
            />
            <ShadcnInput
              type="search"
              value={draft.search}
              onChange={(e) => setDraft({ ...draft, search: e.target.value })}
              aria-label="Cari nama atau email"
              placeholder="Cari nama / email..."
              className="pl-9"
            />
          </div>
          <div className="flex gap-2 min-[400px]:col-span-2">
            <Button
              type="submit"
              disabled={loading || rangeError}
              className="flex-1 rounded-lg bg-primary px-4 py-2 text-sm font-semibold text-white shadow-sm transition-colors hover:bg-primary/90 disabled:cursor-not-allowed disabled:opacity-60 sm:flex-none"
            >
              Cari
            </Button>
            <Button variant="outline" type="button" onClick={resetFilters} disabled={loading} className={`flex-1 sm:flex-none ${secondaryBtnCls}`}>
              Reset
            </Button>
          </div>
          {rangeError && (
            <p role="alert" className="w-full text-sm font-medium text-destructive min-[400px]:col-span-2 ">
              Tanggal Sampai tidak boleh sebelum Dari.
            </p>
          )}
        </form>

        <div className="overflow-x-auto">
          {loading ? (
            <Spinner />
          ) : (
            <ShadcnTable className="w-full text-sm">
              <ShadcnTableHeader>
                <ShadcnTableRow className="border-b border-border text-left text-xs font-semibold uppercase tracking-wide text-muted-foreground  ">
                  <ShadcnTableHead className="px-6 py-3">Pengguna</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3">Tipe</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3">Status</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3">Approval</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3">Waktu</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3">Lokasi</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3">Device</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3">IP</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3 text-right">Aksi</ShadcnTableHead>
                </ShadcnTableRow>
              </ShadcnTableHeader>
              <ShadcnTableBody>
                {rows.map((a) => {
                  const appr = APPROVAL_META[a.approval_status] || APPROVAL_META.pending;
                  const src = SOURCE_META[a.source || "app"] || SOURCE_META.app;
                  return (
                    <ShadcnTableRow key={a.id} className="border-b border-border transition-colors hover:bg-muted/60  ">
                      <ShadcnTableCell className="px-6 py-3">
                        <div className="flex items-center gap-3">
                          <Avatar name={a.user_name} size="h-8 w-8 text-xs" />
                          <div className="min-w-0">
                            <div className="truncate font-medium text-foreground ">{a.user_name || "—"}</div>
                            <div className="truncate text-xs text-muted-foreground ">{a.user_email}</div>
                          </div>
                        </div>
                      </ShadcnTableCell>
                      <ShadcnTableCell className="px-6 py-3">
                        <Pill
                          className={
                            a.type === "check_in"
                              ? "bg-info/10 text-info  "
                              : "bg-accent text-primary  "
                          }
                        >
                          {a.type === "check_in" ? "Masuk" : "Keluar"}
                        </Pill>
                      </ShadcnTableCell>
                      <ShadcnTableCell className="px-6 py-3">
                        <Pill
                          className={
                            a.status === "on_time"
                              ? "bg-success/10 text-success  "
                              : "bg-warning/10 text-warning  "
                          }
                        >
                          {a.status === "on_time" ? "Tepat Waktu" : "Terlambat"}
                        </Pill>
                      </ShadcnTableCell>
                      <ShadcnTableCell className="px-6 py-3">
                        <div className="flex items-center gap-1.5">
                          <Pill className={appr.cls}>{appr.label}</Pill>
                          <Pill className={src.cls}>{src.label}</Pill>
                        </div>
                      </ShadcnTableCell>
                      <ShadcnTableCell className="px-6 py-3 whitespace-nowrap text-muted-foreground ">
                        {formatDateTime(a.occurred_at)}
                      </ShadcnTableCell>
                      <ShadcnTableCell className="max-w-[180px] truncate px-6 py-3 text-muted-foreground " title={a.address}>
                        {a.address || "—"}
                      </ShadcnTableCell>
                      <ShadcnTableCell className="px-6 py-3 text-muted-foreground ">{a.device || "—"}</ShadcnTableCell>
                      <ShadcnTableCell className="px-6 py-3 font-mono text-xs text-muted-foreground ">{a.ip_address || "—"}</ShadcnTableCell>
                      <ShadcnTableCell className="px-6 py-3 text-right">
                        <Button variant="outline"
                          type="button"
                          onClick={(event) => openOverride(a, event)}
                          className="inline-flex items-center gap-1 rounded-lg border border-border px-3 py-1.5 text-xs font-semibold text-muted-foreground transition-colors hover:bg-muted   "
                        >
                          <Icon name="edit" className="h-3.5 w-3.5" />
                        </Button>
                      </ShadcnTableCell>
                    </ShadcnTableRow>
                  );
                })}
                {rows.length === 0 && !loading && (
                  <ShadcnTableRow>
                    <ShadcnTableCell colSpan={9} className="px-6 py-10 text-center text-muted-foreground ">
                      Belum ada data absensi
                    </ShadcnTableCell>
                  </ShadcnTableRow>
                )}
              </ShadcnTableBody>
            </ShadcnTable>
          )}
        </div>

        <Pagination page={query.page} total={total} disabled={loading} onChange={(page) => setQuery({ ...query, page })} />
      </Card>

      {/* Modal Override */}
      {overrideRow && ovForm && (
        <Dialog open onOpenChange={(open) => { if (!open) setOverrideRow(null); }}>
          <DialogContent finalFocus={dialogFocus.finalFocus} showCloseButton={false} className="gap-0 rounded-2xl p-0 shadow-xl sm:max-w-md">
            <div className="max-h-[90vh] overflow-y-auto p-6">
            <div className="mb-4 flex items-center justify-between">
              <DialogTitle className="text-lg font-bold text-foreground">Override Absensi</DialogTitle>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                aria-label="Tutup dialog"
                onClick={() => setOverrideRow(null)}
                className="text-muted-foreground"
              >
                <Icon name="x" className="h-4 w-4" />
              </Button>
            </div>
            <div className="mb-4 rounded-xl bg-muted px-4 py-3 text-sm ">
              <span className="font-semibold text-foreground ">{overrideRow.user_name || "—"}</span>
              <span className="text-muted-foreground "> · {overrideRow.user_email}</span>
            </div>

            <form onSubmit={submitOverride} className="space-y-4">
              <div className="grid grid-cols-2 gap-4">
                <div>
                  <label htmlFor="o-type" className="mb-1.5 block text-sm font-medium text-foreground ">
                    Tipe
                  </label>
                  <Select
                    id="o-type"
                    value={ovForm.type}
                    onValueChange={(v) => setOvForm({ ...ovForm, type: v as OverrideForm["type"] })}
                    options={[
                      { value: "check_in", label: "Masuk" },
                      { value: "check_out", label: "Keluar" },
                    ]}
                  />
                </div>
                <div>
                  <label htmlFor="o-status" className="mb-1.5 block text-sm font-medium text-foreground ">
                    Status
                  </label>
                  <Select
                    id="o-status"
                    value={ovForm.status}
                    onValueChange={(v) => setOvForm({ ...ovForm, status: v as OverrideForm["status"] })}
                    options={[
                      { value: "on_time", label: "Tepat Waktu" },
                      { value: "late", label: "Terlambat" },
                    ]}
                  />
                </div>
              </div>

              <div>
                <label htmlFor="o-date" className="mb-1.5 block text-sm font-medium text-foreground ">
                  Waktu Absen
                </label>
                {/* Nilai tetap format datetime-local (YYYY-MM-DDTHH:mm, zona lokal). */}
                <div className="grid grid-cols-[1fr_8rem] gap-2">
                  <DatePicker
                    id="o-date"
                    value={ovForm.occurred_at.slice(0, 10)}
                    onValueChange={(d) =>
                      setOvForm({ ...ovForm, occurred_at: `${d}T${ovForm.occurred_at.slice(11, 16) || "00:00"}` })
                    }
                  />
                  <TimeInput
                    id="o-time"
                    required
                    aria-label="Jam absen"
                    value={ovForm.occurred_at.slice(11, 16)}
                    onValueChange={(t) =>
                      setOvForm({ ...ovForm, occurred_at: `${ovForm.occurred_at.slice(0, 10)}T${t}` })
                    }
                  />
                </div>
              </div>

              <div>
                <label htmlFor="o-approval" className="mb-1.5 block text-sm font-medium text-foreground ">
                  Status Approval
                </label>
                <Select
                  id="o-approval"
                  value={ovForm.approval_status}
                  onValueChange={(v) => setOvForm({ ...ovForm, approval_status: v as OverrideForm["approval_status"] })}
                  options={[
                    { value: "pending", label: "Menunggu" },
                    { value: "approved", label: "Disetujui" },
                    { value: "rejected", label: "Ditolak" },
                  ]}
                />
              </div>

              <div>
                <label htmlFor="o-reason" className="mb-1.5 block text-sm font-medium text-foreground ">
                  Alasan <span className="text-destructive">*</span>
                </label>
                <ShadcnTextarea
                  id="o-reason"
                  rows={3}
                  required
                  value={ovForm.reason}
                  onChange={(e) => setOvForm({ ...ovForm, reason: e.target.value })}
                  className="resize-none"
                  placeholder="Alasan override wajib diisi..."
                />
              </div>

              {ovError && (
                <div className="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-sm font-medium text-destructive   ">
                  {ovError}
                </div>
              )}

              <div className="flex justify-end gap-2 pt-2">
                <Button variant="outline"
                  type="button"
                  onClick={() => setOverrideRow(null)}
                  className="rounded-lg border border-border px-4 py-2 text-sm font-medium text-muted-foreground hover:bg-muted   "
                >
                  Batal
                </Button>
                <Button
                  type="submit"
                  disabled={ovSaving}
                  className="rounded-lg bg-primary px-4 py-2 text-sm font-semibold text-white shadow-sm transition-colors hover:bg-primary/90 disabled:cursor-not-allowed disabled:opacity-60"
                >
                  {ovSaving ? "Menyimpan..." : "Simpan Override"}
                </Button>
              </div>
            </form>
            </div>
          </DialogContent>
        </Dialog>
      )}

      <AlertDialog open={reminderOpen} onOpenChange={setReminderOpen}>
        <AlertDialogContent finalFocus={dialogFocus.finalFocus}>
          <AlertDialogHeader>
            <AlertDialogTitle>Kirim pengingat absensi?</AlertDialogTitle>
            <AlertDialogDescription>
              Kirim pengingat ke semua pengguna aktif yang belum absen masuk hari ini?
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Batal</AlertDialogCancel>
            <AlertDialogAction disabled={reminding} onClick={remindNotCheckedIn}>
              Kirim pengingat
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </AdminShell>
  );
}
