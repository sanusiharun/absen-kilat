"use client";

import { Button } from "@/components/ui/button";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { Checkbox } from "@/components/ui/checkbox";
import { Input as ShadcnInput } from "@/components/ui/input";
import { Table as ShadcnTable, TableBody as ShadcnTableBody, TableCell as ShadcnTableCell, TableHead as ShadcnTableHead, TableHeader as ShadcnTableHeader, TableRow as ShadcnTableRow } from "@/components/ui/table";

import { useState } from "react";
import { api } from "@/lib/api";
import { Section, useSection, useVisible } from "@/components/section";
import AdminShell from "@/components/admin-shell";
import { Icon } from "@/components/icons";
import { Card, CardHeader, ErrorBanner, Pill, SuccessBanner } from "@/components/ui";
import { Pagination, usePaged } from "@/components/pagination";
import { useDialogReturnFocus } from "@/components/use-dialog-return-focus";
import { Select } from "@/components/fields";
import { GpsButton } from "@/components/gps-button";
import { formatDateTime } from "@/lib/format";

type Location = {
  id: string;
  name: string;
  type: "office" | "client" | "field";
  lat: number;
  lng: number;
  radius_m: number;
  active: boolean;
  created_at?: string;
};

type QrToken = {
  id: string;
  location_id: string;
  location_name?: string;
  active: boolean;
  url?: string; // hanya ada bila token masih aktif dan belum kedaluwarsa
  expires_at?: string;
  created_at?: string;
};

type FreshQr = {
  url: string;
  dataUrl: string;
  locationName: string;
};

type LocForm = {
  name: string;
  type: "office" | "client" | "field";
  lat: string;
  lng: string;
  radius_m: string;
  active: boolean;
};

const EMPTY_FORM: LocForm = { name: "", type: "office", lat: "", lng: "", radius_m: "100", active: true };

const TYPE_META: Record<Location["type"], { label: string; cls: string }> = {
  office: { label: "Kantor", cls: "bg-accent text-primary  " },
  client: { label: "Klien", cls: "bg-info/10 text-info  " },
  field: { label: "Lapangan", cls: "bg-warning/10 text-warning  " },
};

export default function LokasiPage() {
  const locSection = useSection((signal) => api<{ locations: Location[] }>("/admin/locations?all=1", { signal }));
  const locs = locSection.data?.locations ?? [];
  const [error, setError] = useState("");
  const [success, setSuccess] = useState("");

  // Modal state: null = tertutup, "add" = tambah, selain itu id lokasi yang diedit
  const [modal, setModal] = useState<string | null>(null);
  const dialogFocus = useDialogReturnFocus();
  const [pendingRevoke, setPendingRevoke] = useState<QrToken | null>(null);
  const [form, setForm] = useState<LocForm>(EMPTY_FORM);
  const [formError, setFormError] = useState("");
  const [saving, setSaving] = useState(false);
  const [busyId, setBusyId] = useState<string | null>(null);

  // ---- QR management (Fase C) ----
  const [qrRef, qrVisible] = useVisible();
  const qrSection = useSection(
    async (signal) => {
      try {
        const d = await api<{ tokens: QrToken[] }>("/admin/qr", { signal });
        return d.tokens || [];
      } catch (err) {
        const msg = err instanceof Error ? err.message : String(err);
        if (/NOT_FOUND|not found|404/i.test(msg)) {
          throw new Error("Fitur QR belum tersedia di server. Silakan coba lagi nanti.");
        }
        if (/401|403/.test(msg)) return [];
        throw err;
      }
    },
    "",
    qrVisible,
  );
  const qrTokens = qrSection.data ?? [];
  const [qrError, setQrError] = useState("");
  const [qrSuccess, setQrSuccess] = useState("");
  const [qrBusy, setQrBusy] = useState<string | null>(null); // id token / lokasi yang sedang diproses
  const [freshQr, setFreshQr] = useState<FreshQr | null>(null);
  const [copied, setCopied] = useState(false);
  const pagedLocs = usePaged(locs);
  const pagedActive = usePaged(locs.filter((l) => l.active));
  const pagedTokens = usePaged(qrTokens);

  function openAdd(event: React.MouseEvent<HTMLButtonElement>) {
    dialogFocus.rememberTrigger(event);
    setForm(EMPTY_FORM);
    setFormError("");
    setModal("add");
  }

  function openEdit(l: Location, event: React.MouseEvent<HTMLButtonElement>) {
    dialogFocus.rememberTrigger(event);
    setForm({
      name: l.name,
      type: l.type,
      lat: String(l.lat),
      lng: String(l.lng),
      radius_m: String(l.radius_m),
      active: l.active,
    });
    setFormError("");
    setModal(l.id);
  }

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setFormError("");
    setSaving(true);
    try {
      const body = {
        name: form.name.trim(),
        type: form.type,
        lat: Number(form.lat),
        lng: Number(form.lng),
        radius_m: Number(form.radius_m),
        active: form.active,
      };
      if (modal === "add") {
        await api<{ location: Location }>("/admin/locations", {
          method: "POST",
          body: JSON.stringify(body),
        });
        setSuccess("Lokasi baru berhasil ditambahkan");
      } else if (modal) {
        await api<{ location: Location }>(`/admin/locations/${modal}`, {
          method: "PATCH",
          body: JSON.stringify(body),
        });
        setSuccess("Lokasi berhasil diperbarui");
      }
      setModal(null);
      locSection.reload();
    } catch (err) {
      setFormError(err instanceof Error ? err.message : "Gagal menyimpan lokasi");
    } finally {
      setSaving(false);
    }
  }

  async function toggleActive(l: Location) {
    setBusyId(l.id);
    setError("");
    setSuccess("");
    try {
      await api<{ location: Location }>(`/admin/locations/${l.id}`, {
        method: "PATCH",
        body: JSON.stringify({ active: !l.active }),
      });
      setSuccess(l.active ? "Lokasi dinonaktifkan" : "Lokasi diaktifkan kembali");
      locSection.reload();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal mengubah status lokasi");
    } finally {
      setBusyId(null);
    }
  }

  // ---- QR management handlers ----

  async function showQr(url: string, locationName: string) {
    // Gambar QR dibuat dari URL publik (npm qrcode); kalau gagal -> teks URL saja
    let dataUrl = "";
    try {
      const QRCode = (await import("qrcode")).default;
      dataUrl = await QRCode.toDataURL(url, { width: 240, margin: 2 });
    } catch {
      dataUrl = "";
    }
    setCopied(false);
    setFreshQr({ url, dataUrl, locationName });
  }

  async function generateQr(l: Location, event: React.MouseEvent<HTMLButtonElement>) {
    dialogFocus.rememberTrigger(event);
    setQrBusy(l.id);
    setQrError("");
    setQrSuccess("");
    setCopied(false);
    try {
      const d = await api<{ token: string; url: string }>("/admin/qr", {
        method: "POST",
        body: JSON.stringify({ location_id: l.id }),
      });
      await showQr(d.url, l.name);
      setQrSuccess(`QR untuk "${l.name}" berhasil dibuat`);
      qrSection.reload();
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      setQrError(
        /NOT_FOUND|not found|404/i.test(msg)
          ? "Fitur QR belum tersedia di server. Silakan coba lagi nanti."
          : msg,
      );
      qrSection.reload(); // mis. QR sudah dibuat dari sesi lain
    } finally {
      setQrBusy(null);
    }
  }

  async function revokeQr(t: QrToken) {
    setQrBusy(t.id);
    setQrError("");
    setQrSuccess("");
    try {
      await api<{ ok: boolean }>(`/admin/qr/${t.id}`, { method: "DELETE" });
      setQrSuccess("Token QR dicabut (revoke)");
      qrSection.reload();
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      setQrError(
        /NOT_FOUND|not found|404/i.test(msg)
          ? "Fitur QR belum tersedia di server. Silakan coba lagi nanti."
          : msg,
      );
    } finally {
      setQrBusy(null);
      setPendingRevoke(null);
    }
  }

  async function copyQrUrl(url: string) {
    try {
      await navigator.clipboard.writeText(url);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      // Fallback lama: pilih teks
      setQrError("Gagal menyalin otomatis. Silakan salin URL secara manual.");
    }
  }

  const total = locs.length;
  const activeCount = locs.filter((l) => l.active).length;
  const locsWithQr = new Set(qrTokens.filter((t) => t.url).map((t) => t.location_id));

  return (
    <AdminShell title="Lokasi" subtitle="Kelola titik lokasi absensi">
      <ErrorBanner message={error} onClose={() => setError("")} />
      <SuccessBanner message={success} onClose={() => setSuccess("")} />

      {/* Ringkasan kecil */}
      <div className="mb-6 grid grid-cols-1 gap-4 sm:grid-cols-3">
        <div className="rounded-2xl bg-card p-5 shadow-sm ring-1 ring-border  ">
          <div className="text-3xl font-bold text-foreground ">{locSection.data ? total : "—"}</div>
          <div className="mt-1 text-xs font-medium text-muted-foreground ">Total lokasi</div>
        </div>
        <div className="rounded-2xl bg-card p-5 shadow-sm ring-1 ring-border  ">
          <div className="text-3xl font-bold text-success ">{locSection.data ? activeCount : "—"}</div>
          <div className="mt-1 text-xs font-medium text-muted-foreground ">Lokasi aktif</div>
        </div>
        <div className="rounded-2xl bg-card p-5 shadow-sm ring-1 ring-border  ">
          <div className="text-3xl font-bold text-muted-foreground">{locSection.data ? total - activeCount : "—"}</div>
          <div className="mt-1 text-xs font-medium text-muted-foreground ">Lokasi nonaktif</div>
        </div>
      </div>

      <Card>
        <CardHeader
          title="Daftar Lokasi"
          subtitle="Tambah, ubah, atau nonaktifkan titik lokasi"
          right={
            <Button
              type="button"
              onClick={openAdd}
              className="inline-flex items-center gap-1.5 rounded-lg bg-primary px-3.5 py-2 text-xs font-semibold text-white shadow-sm transition-colors hover:bg-primary/90"
            >
              <Icon name="plus" className="h-4 w-4" />
              Tambah Lokasi
            </Button>
          }
        />

        <div className="overflow-x-auto">
          <Section state={locSection} minHeight={480}>
          {() => (
            <ShadcnTable className="w-full text-sm">
              <ShadcnTableHeader>
                <ShadcnTableRow className="border-b border-border text-left text-xs font-semibold uppercase tracking-wide text-muted-foreground  ">
                  <ShadcnTableHead className="px-6 py-3">Nama</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3">Tipe</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3">Lat / Lng</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3 text-right">Radius</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3">Status</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3 text-right">Aksi</ShadcnTableHead>
                </ShadcnTableRow>
              </ShadcnTableHeader>
              <ShadcnTableBody>
                {pagedLocs.rows.map((l) => (
                  <ShadcnTableRow key={l.id} className="border-b border-border transition-colors hover:bg-muted/60  ">
                    <ShadcnTableCell className="px-6 py-3 font-medium text-foreground ">{l.name}</ShadcnTableCell>
                    <ShadcnTableCell className="px-6 py-3">
                      <Pill className={TYPE_META[l.type].cls}>{TYPE_META[l.type].label}</Pill>
                    </ShadcnTableCell>
                    <ShadcnTableCell className="px-6 py-3 font-mono text-xs text-muted-foreground ">
                      {l.lat.toFixed(4)}, {l.lng.toFixed(4)}
                    </ShadcnTableCell>
                    <ShadcnTableCell className="px-6 py-3 text-right text-muted-foreground ">{l.radius_m} m</ShadcnTableCell>
                    <ShadcnTableCell className="px-6 py-3">
                      <Pill
                        className={
                          l.active
                            ? "bg-success/10 text-success  "
                            : "bg-destructive/10 text-destructive  "
                        }
                      >
                        <span className={`h-1.5 w-1.5 rounded-full ${l.active ? "bg-success" : "bg-destructive"}`} />
                        {l.active ? "Aktif" : "Nonaktif"}
                      </Pill>
                    </ShadcnTableCell>
                    <ShadcnTableCell className="px-6 py-3">
                      <div className="flex items-center justify-end gap-2">
                        <Button variant="outline"
                          type="button"
                          disabled={busyId === l.id}
                          onClick={(event) => openEdit(l, event)}
                          className="inline-flex items-center gap-1 rounded-lg border border-border px-3 py-1.5 text-xs font-semibold text-muted-foreground transition-colors hover:bg-muted disabled:opacity-50   "
                        >
                          <Icon name="edit" className="h-3.5 w-3.5" />
                          Edit
                        </Button>
                        <Button variant="outline"
                          type="button"
                          disabled={busyId === l.id}
                          onClick={() => toggleActive(l)}
                          className={`rounded-lg px-3 py-1.5 text-xs font-semibold transition-colors disabled:opacity-50 ${
                            l.active
                              ? "border border-destructive/30 text-destructive hover:bg-destructive/10   "
                              : "border border-success/30 text-success hover:bg-success/10   "
                          }`}
                        >
                          {l.active ? "Nonaktifkan" : "Aktifkan"}
                        </Button>
                      </div>
                    </ShadcnTableCell>
                  </ShadcnTableRow>
                ))}
                {locs.length === 0 && (
                  <ShadcnTableRow>
                    <ShadcnTableCell colSpan={6} className="px-6 py-10 text-center text-muted-foreground ">
                      Belum ada data lokasi
                    </ShadcnTableCell>
                  </ShadcnTableRow>
                )}
              </ShadcnTableBody>
            </ShadcnTable>
          )}
          </Section>
        </div>
        <Pagination {...pagedLocs.pager} />
      </Card>

      {/* ===== Manajemen QR Absensi (Fase C) ===== */}
      <div ref={qrRef} className="mt-8">
        <ErrorBanner message={qrError} onClose={() => setQrError("")} />
        <SuccessBanner message={qrSuccess} onClose={() => setQrSuccess("")} />

        <Card>
          <CardHeader
            title="QR Absensi"
            subtitle="Buat token QR per lokasi aktif untuk absensi publik tanpa login"
          />

          {/* Tombol buat QR per lokasi aktif */}
          <div className="border-b border-border px-6 py-4 ">
            <div className="mb-2 text-[11px] font-semibold uppercase tracking-wide text-muted-foreground ">
              Lokasi Aktif
            </div>
            {!locSection.data ? (
              <p className="text-xs text-muted-foreground ">
                {locSection.loading ? "Memuat lokasi..." : "Daftar lokasi belum berhasil dimuat."}
              </p>
            ) : locs.filter((l) => l.active).length === 0 ? (
              <p className="text-xs text-muted-foreground ">
                Tidak ada lokasi aktif. Aktifkan lokasi terlebih dahulu untuk membuat QR.
              </p>
            ) : (
              <div className="flex flex-wrap gap-2">
                {pagedActive.rows.map((l) => (
                    <Button variant="outline"
                      key={l.id}
                      type="button"
                      disabled={qrBusy === l.id || qrSection.loading || locsWithQr.has(l.id)}
                      title={locsWithQr.has(l.id) ? "Revoke QR aktif dulu untuk membuat yang baru" : undefined}
                      onClick={(event) => void generateQr(l, event)}
                      className="inline-flex items-center gap-1.5 rounded-lg border border-primary/30 bg-accent px-3 py-2 text-xs font-semibold text-primary transition-colors hover:bg-accent disabled:opacity-50    "
                    >
                      <Icon name="qrcode" className="h-4 w-4" />
                      {qrBusy === l.id
                        ? "Membuat..."
                        : locsWithQr.has(l.id)
                          ? `QR aktif · ${l.name}`
                          : `Buat QR · ${l.name}`}
                    </Button>
                  ))}
              </div>
            )}
          </div>

          <Pagination {...pagedActive.pager} />

          {/* Daftar token */}
          <div className="overflow-x-auto">
            <Section state={qrSection}>
            {() => qrTokens.length === 0 ? (
              <div className="flex flex-col items-center px-6 py-10 text-center">
                <div className="flex h-12 w-12 items-center justify-center rounded-2xl bg-muted text-muted-foreground  ">
                  <Icon name="qrcode" className="h-6 w-6" />
                </div>
                <p className="mt-3 text-sm font-semibold text-foreground ">Belum ada token QR</p>
                <p className="mt-1 text-xs text-muted-foreground ">
                  Klik &quot;Buat QR&quot; pada salah satu lokasi aktif di atas.
                </p>
              </div>
            ) : (
              <ShadcnTable className="w-full text-sm">
                <ShadcnTableHeader>
                  <ShadcnTableRow className="border-b border-border text-left text-xs font-semibold uppercase tracking-wide text-muted-foreground  ">
                    <ShadcnTableHead className="px-6 py-3">Lokasi</ShadcnTableHead>
                    <ShadcnTableHead className="px-6 py-3">Status</ShadcnTableHead>
                    <ShadcnTableHead className="px-6 py-3">Dibuat</ShadcnTableHead>
                    <ShadcnTableHead className="px-6 py-3 text-right">Aksi</ShadcnTableHead>
                  </ShadcnTableRow>
                </ShadcnTableHeader>
                <ShadcnTableBody>
                  {pagedTokens.rows.map((t) => (
                    <ShadcnTableRow
                      key={t.id}
                      className="border-b border-border transition-colors hover:bg-muted/60  "
                    >
                      <ShadcnTableCell className="px-6 py-3 font-medium text-foreground ">
                        {t.location_name || t.location_id || "—"}
                      </ShadcnTableCell>
                      <ShadcnTableCell className="px-6 py-3">
                        <Pill
                          className={
                            t.active
                              ? "bg-success/10 text-success  "
                              : "bg-destructive/10 text-destructive  "
                          }
                        >
                          {!t.active ? "Nonaktif" : !t.url && t.expires_at ? "Kedaluwarsa" : "Aktif"}
                        </Pill>
                      </ShadcnTableCell>
                      <ShadcnTableCell className="px-6 py-3 whitespace-nowrap text-muted-foreground ">
                        {t.created_at ? formatDateTime(t.created_at) : "—"}
                      </ShadcnTableCell>
                      <ShadcnTableCell className="px-6 py-3">
                        <div className="flex items-center justify-end gap-2">
                          {t.url && (
                            <Button variant="outline"
                              type="button"
                              onClick={() => showQr(t.url!, t.location_name || "Lokasi")}
                              className="inline-flex items-center gap-1 rounded-lg border border-border px-3 py-1.5 text-xs font-semibold text-muted-foreground transition-colors hover:bg-muted   "
                            >
                              <Icon name="qrcode" className="h-3.5 w-3.5" />
                              Lihat QR
                            </Button>
                          )}
                          <Button variant="outline"
                            type="button"
                            disabled={qrBusy === t.id}
                            onClick={(event) => {
                              dialogFocus.rememberTrigger(event);
                              setPendingRevoke(t);
                            }}
                            className="inline-flex items-center gap-1 rounded-lg border border-destructive/30 px-3 py-1.5 text-xs font-semibold text-destructive transition-colors hover:bg-destructive/10 disabled:opacity-50   "
                          >
                            {qrBusy === t.id ? "Memproses..." : "Revoke"}
                          </Button>
                        </div>
                      </ShadcnTableCell>
                    </ShadcnTableRow>
                  ))}
                </ShadcnTableBody>
              </ShadcnTable>
            )}
            </Section>
          </div>
          <Pagination {...pagedTokens.pager} />
        </Card>
      </div>

      {/* Modal preview QR */}
      {freshQr && (
        <Dialog open onOpenChange={(open) => { if (!open) setFreshQr(null); }}>
          <DialogContent finalFocus={dialogFocus.finalFocus} showCloseButton={false} className="gap-0 rounded-2xl p-6 shadow-xl sm:max-w-sm">
            <div className="mb-4 flex items-center justify-between">
              <DialogTitle className="text-lg font-bold text-foreground">QR Absensi</DialogTitle>
              <Button
                type="button"
                onClick={() => setFreshQr(null)}
                variant="ghost"
                size="icon"
                aria-label="Tutup panel QR"
                className="text-muted-foreground"
              >
                <Icon name="x" className="h-4 w-4" />
              </Button>
            </div>
            <DialogDescription className="mb-4 text-sm">
              QR untuk <span className="font-semibold text-foreground">{freshQr.locationName}</span>.
              Karyawan memindai QR ini lalu mengisi form absensi publik.
            </DialogDescription>
            <div className="flex justify-center rounded-2xl border border-border bg-card p-4 ">
              {freshQr.dataUrl ? (
                // eslint-disable-next-line @next/next/no-img-element
                <img src={freshQr.dataUrl} alt={`QR Absensi ${freshQr.locationName}`} className="h-48 w-48" />
              ) : (
                <div className="flex h-48 w-48 items-center justify-center rounded-xl bg-muted text-xs text-muted-foreground  ">
                  Gambar QR tidak tersedia
                </div>
              )}
            </div>
            <div className="mt-4">
              <div className="mb-1 text-[11px] font-semibold uppercase tracking-wide text-muted-foreground ">
                URL Publik
              </div>
              <div className="flex items-center gap-2">
                <ShadcnInput
                  readOnly
                  value={freshQr.url}
                  onFocus={(e) => e.target.select()}
                  className="w-full rounded-lg border border-border bg-muted px-3 py-2 font-mono text-xs text-muted-foreground focus:outline-none   "
                />
                <Button
                  type="button"
                  onClick={() => copyQrUrl(freshQr.url)}
                  className="inline-flex shrink-0 items-center gap-1 rounded-lg bg-primary px-3 py-2 text-xs font-semibold text-white shadow-sm transition-colors hover:bg-primary/90"
                >
                  <Icon name={copied ? "check" : "copy"} className="h-3.5 w-3.5" />
                  {copied ? "Tersalin" : "Salin"}
                </Button>
              </div>
            </div>
            <div className="mt-5 flex justify-end">
              <Button
                type="button"
                onClick={() => setFreshQr(null)}
                variant="outline"
                className="rounded-lg px-4 py-2 text-sm font-medium"
              >
                Tutup
              </Button>
            </div>
          </DialogContent>
        </Dialog>
      )}

      {/* Modal tambah/edit lokasi */}
      {modal !== null && (
        <Dialog open onOpenChange={(open) => { if (!open) setModal(null); }}>
          <DialogContent finalFocus={dialogFocus.finalFocus} showCloseButton={false} className="gap-0 rounded-2xl p-0 shadow-xl sm:max-w-md">
            <div className="max-h-[90vh] overflow-y-auto p-6">
            <div className="mb-4 flex items-center justify-between">
              <DialogTitle className="text-lg font-bold text-foreground">
                {modal === "add" ? "Tambah Lokasi" : "Edit Lokasi"}
              </DialogTitle>
              <Button
                type="button"
                onClick={() => setModal(null)}
                variant="ghost"
                size="icon"
                aria-label="Tutup dialog"
                className="text-muted-foreground"
              >
                <Icon name="x" className="h-4 w-4" />
              </Button>
            </div>

            <form onSubmit={submit} className="space-y-4">
              <div>
                <label htmlFor="l-name" className="mb-1.5 block text-sm font-medium text-foreground ">
                  Nama Lokasi
                </label>
                <ShadcnInput
                  id="l-name"
                  required
                  value={form.name}
                  onChange={(e) => setForm({ ...form, name: e.target.value })}
                  placeholder="cth: Kantor Pusat"
                />
              </div>
              <div>
                <label htmlFor="l-type" className="mb-1.5 block text-sm font-medium text-foreground ">
                  Tipe
                </label>
                <Select
                  id="l-type"
                  value={form.type}
                  onValueChange={(v) => setForm({ ...form, type: v as LocForm["type"] })}
                  options={[
                    { value: "office", label: "Kantor" },
                    { value: "client", label: "Klien" },
                    { value: "field", label: "Lapangan" },
                  ]}
                />
              </div>
              <div className="grid grid-cols-2 gap-4">
                <div>
                  <label htmlFor="l-lat" className="mb-1.5 block text-sm font-medium text-foreground ">
                    Latitude
                  </label>
                  <ShadcnInput
                    id="l-lat"
                    required
                    type="number"
                    step="any"
                    value={form.lat}
                    onChange={(e) => setForm({ ...form, lat: e.target.value })}
                    placeholder="-6.2088"
                  />
                </div>
                <div>
                  <label htmlFor="l-lng" className="mb-1.5 block text-sm font-medium text-foreground ">
                    Longitude
                  </label>
                  <ShadcnInput
                    id="l-lng"
                    required
                    type="number"
                    step="any"
                    value={form.lng}
                    onChange={(e) => setForm({ ...form, lng: e.target.value })}
                    placeholder="106.8456"
                  />
                </div>
              </div>
              <GpsButton onPosition={(lat, lng) => setForm((f) => ({ ...f, lat, lng }))} />
              <div>
                <label htmlFor="l-radius" className="mb-1.5 block text-sm font-medium text-foreground ">
                  Radius (meter)
                </label>
                <ShadcnInput
                  id="l-radius"
                  required
                  type="number"
                  min={1}
                  value={form.radius_m}
                  onChange={(e) => setForm({ ...form, radius_m: e.target.value })}
                />
              </div>
              <label className="flex cursor-pointer items-center gap-3">
                <Checkbox
                  checked={form.active}
                  onCheckedChange={(checked) => setForm({ ...form, active: checked === true })}
                />
                <span className="text-sm font-medium text-foreground ">Lokasi aktif</span>
              </label>

              {formError && (
                <div className="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-sm font-medium text-destructive   ">
                  {formError}
                </div>
              )}

              <div className="flex justify-end gap-2 pt-2">
                <Button
                  type="button"
                  onClick={() => setModal(null)}
                  variant="outline"
                  className="rounded-lg px-4 py-2 text-sm font-medium"
                >
                  Batal
                </Button>
                <Button
                  type="submit"
                  disabled={saving}
                  className="rounded-lg bg-primary px-4 py-2 text-sm font-semibold text-white shadow-sm transition-colors hover:bg-primary/90 disabled:cursor-not-allowed disabled:opacity-60"
                >
                  {saving ? "Menyimpan..." : "Simpan"}
                </Button>
              </div>
            </form>
            </div>
          </DialogContent>
        </Dialog>
      )}
      <AlertDialog
        open={pendingRevoke !== null}
        onOpenChange={(open) => {
          if (!open && !qrBusy) setPendingRevoke(null);
        }}
      >
        <AlertDialogContent finalFocus={dialogFocus.finalFocus}>
          <AlertDialogHeader>
            <AlertDialogTitle>Cabut token QR?</AlertDialogTitle>
            <AlertDialogDescription>
              {pendingRevoke
                ? `Token QR untuk ${pendingRevoke.location_name || "lokasi ini"} akan dicabut dan tidak bisa dipakai untuk absen lagi.`
                : "Token QR akan dicabut."}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={qrBusy !== null}>Batal</AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              disabled={qrBusy !== null}
              onClick={() => pendingRevoke && void revokeQr(pendingRevoke)}
            >
              {qrBusy ? "Mencabut..." : "Cabut token"}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </AdminShell>
  );
}
