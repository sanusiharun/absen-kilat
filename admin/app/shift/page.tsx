"use client";

import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { Checkbox } from "@/components/ui/checkbox";
import { Input as ShadcnInput } from "@/components/ui/input";
import { Table as ShadcnTable, TableBody as ShadcnTableBody, TableCell as ShadcnTableCell, TableHead as ShadcnTableHead, TableHeader as ShadcnTableHeader, TableRow as ShadcnTableRow } from "@/components/ui/table";

// Halaman master data shift (EPIC #60, prasyarat S5).
// Endpoint yang dipakai (lihat backend/internal/transport/shift_handler.go):
//   GET   /admin/shifts?all=true|false -> { shifts: [...] }
//   POST  /admin/shifts               -> 201 { shift }
//   PATCH /admin/shifts/{id}          -> 200 { shift }
// `crosses_midnight` diturunkan server (end_time <= start_time), jadi tidak
// pernah dikirim dari form. Validasi server dibatasi 0..120 grace dan
// 0..480 break; aturan yang sama diperiksa di klien agar user tidak menunggu
// round-trip hanya untuk typo.

import { useCallback, useEffect, useMemo, useState } from "react";
import { useRouter } from "next/navigation";
import { UnauthorizedError, api, clearToken, getToken } from "@/lib/api";
import AdminShell from "@/components/admin-shell";
import { Icon } from "@/components/icons";
import { Card, CardHeader, ErrorBanner, Pill, Spinner, inputCls } from "@/components/ui";
import { Pagination, usePaged } from "@/components/pagination";
import { useDialogReturnFocus } from "@/components/use-dialog-return-focus";
import { Select } from "@/components/fields";

type Shift = {
  id: string;
  code: string;
  name: string;
  start_time: string;
  end_time: string;
  crosses_midnight: boolean;
  grace_minutes: number;
  break_minutes: number;
  location_id: string;
  active: boolean;
};

type LocationOption = { id: string; name: string; active: boolean };

type ShiftForm = {
  code: string;
  name: string;
  start_time: string;
  end_time: string;
  grace_minutes: string;
  break_minutes: string;
  location_id: string;
  active: boolean;
};

type FieldErrors = Partial<Record<keyof ShiftForm, string>>;

const EMPTY_FORM: ShiftForm = {
  code: "",
  name: "",
  start_time: "08:00",
  end_time: "17:00",
  grace_minutes: "15",
  break_minutes: "0",
  location_id: "",
  active: true,
};

const TIME_RE = /^([01][0-9]|2[0-3]):[0-5][0-9]$/;
const CODE_RE = /^[A-Z0-9-]{2,20}$/;

const FIELD_LABELS: Record<string, string> = {
  code: "Kode",
  name: "Nama",
  start_time: "Jam mulai",
  end_time: "Jam selesai",
  grace_minutes: "Grace",
  break_minutes: "Istirahat",
  location_id: "Lokasi",
};

// API hanya mengirim satu pesan (tanpa peta per-field), contoh:
//   validation error: field "code" — shift code already exists
// Kalau nama field-nya bisa dibaca, pesan ditempel pada input yang salah.
function parseFieldMessage(msg: string): { field: keyof ShiftForm; message: string } | null {
  const m = msg.match(/field "([a-z_]+)"\s*[—-]\s*(.+)$/);
  if (!m) return null;
  const field = m[1] as keyof ShiftForm;
  if (!(field in FIELD_LABELS)) return null;
  return { field, message: m[2].trim() };
}

function validateForm(form: ShiftForm): FieldErrors {
  const errors: FieldErrors = {};
  const code = form.code.trim().toUpperCase();
  const name = form.name.trim();

  if (!CODE_RE.test(code)) {
    errors.code = "Kode 2–20 karakter, hanya A–Z, 0–9, atau tanda hubung (-).";
  }
  if (!name) {
    errors.name = "Nama shift wajib diisi.";
  } else if (name.length > 80) {
    errors.name = "Nama maksimal 80 karakter.";
  }
  if (!TIME_RE.test(form.start_time)) {
    errors.start_time = "Jam mulai harus berformat HH:MM (00:00–23:59).";
  }
  if (!TIME_RE.test(form.end_time)) {
    errors.end_time = "Jam selesai harus berformat HH:MM (00:00–23:59).";
  } else if (form.start_time === form.end_time) {
    errors.end_time = "Jam selesai harus berbeda dari jam mulai (shift 24 jam tidak didukung).";
  }

  const grace = Number(form.grace_minutes);
  if (!Number.isInteger(grace) || grace < 0 || grace > 120) {
    errors.grace_minutes = "Grace harus bilangan bulat 0–120 menit.";
  }
  const brk = Number(form.break_minutes);
  if (!Number.isInteger(brk) || brk < 0 || brk > 480) {
    errors.break_minutes = "Istirahat harus bilangan bulat 0–480 menit.";
  }
  return errors;
}

/** Format jam "HH:MM" apa adanya; data server sudah dalam bentuk itu. */
function shiftTimeRange(s: Shift): string {
  return `${s.start_time} – ${s.end_time}`;
}

export default function ShiftPage() {
  const router = useRouter();
  const [shifts, setShifts] = useState<Shift[]>([]);
  const [locations, setLocations] = useState<LocationOption[]>([]);
  const [showAll, setShowAll] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [success, setSuccess] = useState("");

  // modal: null = tertutup, "add" = tambah, selain itu id shift yang diubah.
  const [modal, setModal] = useState<string | null>(null);
  const dialogFocus = useDialogReturnFocus();
  const [form, setForm] = useState<ShiftForm>(EMPTY_FORM);
  const [fieldErrors, setFieldErrors] = useState<FieldErrors>({});
  const [formError, setFormError] = useState("");
  const [saving, setSaving] = useState(false);
  const [busyId, setBusyId] = useState<string | null>(null);
  const paged = usePaged(shifts, String(showAll));

  const handleAuthFailure = useCallback(
    (err: unknown) => {
      if (err instanceof UnauthorizedError) {
        // lib/api sudah membersihkan token dan mengarahkan ke /login.
        setError(err.message);
        return true;
      }
      if (err instanceof Error && err.message.includes("401")) {
        clearToken();
        router.replace("/login");
        return true;
      }
      return false;
    },
    [router],
  );

  const loadLocations = useCallback(async () => {
    try {
      // all=1 supaya nama lokasi nonaktif tetap terbaca di tabel; pilihan di
      // form hanya menawarkan lokasi aktif (server menolak lokasi nonaktif).
      const d = await api<{ locations: LocationOption[] }>("/admin/locations?all=1");
      setLocations(d.locations ?? []);
    } catch (err) {
      if (handleAuthFailure(err)) return;
      // Daftar lokasi hanya pelengkap; kegagalannya tidak boleh menutup halaman.
      setLocations([]);
    }
  }, [handleAuthFailure]);

  const load = useCallback(async () => {
    if (!getToken()) {
      router.replace("/login");
      return;
    }
    setLoading(true);
    setError("");
    try {
      const d = await api<{ shifts: Shift[] }>(`/admin/shifts?all=${showAll ? "true" : "false"}`);
      setShifts(d.shifts ?? []);
    } catch (err) {
      if (!handleAuthFailure(err)) {
        setError(err instanceof Error ? err.message : "Gagal memuat data shift.");
      }
    } finally {
      setLoading(false);
    }
  }, [handleAuthFailure, router, showAll]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- pemuatan data disengaja: effect memanggil loader yang menyalakan state loading.
    load();
  }, [load]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- data pendukung (nama lokasi) dimuat sekali di awal.
    loadLocations();
  }, [loadLocations]);

  const locationName = useMemo(() => {
    const map = new Map<string, string>();
    for (const l of locations) map.set(l.id, l.name);
    return map;
  }, [locations]);

  const activeLocations = useMemo(() => locations.filter((l) => l.active), [locations]);

  function openAdd(event: React.MouseEvent<HTMLButtonElement>) {
    dialogFocus.rememberTrigger(event);
    setForm(EMPTY_FORM);
    setFieldErrors({});
    setFormError("");
    setModal("add");
  }

  function openEdit(s: Shift, event: React.MouseEvent<HTMLButtonElement>) {
    dialogFocus.rememberTrigger(event);
    setForm({
      code: s.code,
      name: s.name,
      start_time: s.start_time,
      end_time: s.end_time,
      grace_minutes: String(s.grace_minutes),
      break_minutes: String(s.break_minutes),
      location_id: s.location_id ?? "",
      active: s.active,
    });
    setFieldErrors({});
    setFormError("");
    setModal(s.id);
  }

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setFormError("");
    const errors = validateForm(form);
    setFieldErrors(errors);
    if (Object.keys(errors).length > 0) return;

    setSaving(true);
    try {
      const body: Record<string, unknown> = {
        code: form.code.trim().toUpperCase(),
        name: form.name.trim(),
        start_time: form.start_time,
        end_time: form.end_time,
        grace_minutes: Number(form.grace_minutes),
        break_minutes: Number(form.break_minutes),
        active: form.active,
      };
      // location_id opsional: string kosong berarti "tanpa lokasi", dan
      // mengirim "" akan ditolak sebagai lokasi tidak ditemukan.
      if (form.location_id) body.location_id = form.location_id;

      if (modal === "add") {
        await api<{ shift: Shift }>("/admin/shifts", {
          method: "POST",
          body: JSON.stringify(body),
        });
        setSuccess("Shift baru berhasil ditambahkan.");
      } else if (modal) {
        await api<{ shift: Shift }>(`/admin/shifts/${modal}`, {
          method: "PATCH",
          body: JSON.stringify(body),
        });
        setSuccess("Shift berhasil diperbarui.");
      }
      setModal(null);
      load();
    } catch (err) {
      if (handleAuthFailure(err)) {
        setModal(null);
        return;
      }
      const msg = err instanceof Error ? err.message : "Gagal menyimpan shift.";
      if (/^422|VALIDATION_ERROR/i.test(msg)) {
        const parsed = parseFieldMessage(msg);
        if (parsed) {
          setFieldErrors({ [parsed.field]: parsed.message });
          setFormError(`${FIELD_LABELS[parsed.field]}: ${parsed.message}`);
        } else {
          setFormError(`Data ditolak server: ${msg}`);
        }
      } else {
        setFormError(msg);
      }
    } finally {
      setSaving(false);
    }
  }

  async function toggleActive(s: Shift) {
    setBusyId(s.id);
    setError("");
    setSuccess("");
    try {
      await api<{ shift: Shift }>(`/admin/shifts/${s.id}`, {
        method: "PATCH",
        body: JSON.stringify({ active: !s.active }),
      });
      setSuccess(s.active ? `Shift ${s.code} dinonaktifkan.` : `Shift ${s.code} diaktifkan kembali.`);
      load();
    } catch (err) {
      if (!handleAuthFailure(err)) {
        setError(err instanceof Error ? err.message : "Gagal mengubah status shift.");
      }
    } finally {
      setBusyId(null);
    }
  }

  const total = shifts.length;
  const activeCount = shifts.filter((s) => s.active).length;
  const crossingCount = shifts.filter((s) => s.crosses_midnight).length;

  // Pratinjau lintas tengah malam mengikuti aturan server: end <= start.
  const formCrosses =
    TIME_RE.test(form.start_time) && TIME_RE.test(form.end_time) && form.end_time <= form.start_time;

  // Saat mengubah shift yang lokasinya sudah nonaktif, nilainya tetap harus
  // bisa tampil walau tidak ada di daftar lokasi aktif.
  const locationOptions = [
    { value: "", label: "— Tanpa lokasi —" },
    ...activeLocations.map((l) => ({ value: l.id, label: l.name })),
  ];
  if (form.location_id && !activeLocations.some((l) => l.id === form.location_id)) {
    locationOptions.push({
      value: form.location_id,
      label: `${locationName.get(form.location_id) ?? "Lokasi"} (nonaktif)`,
    });
  }

  return (
    <AdminShell title="Master Shift" subtitle="Kelola jam kerja shift dan toleransi keterlambatan">
      <ErrorBanner message={error} />
      {success && (
        <div className="mb-6 rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm font-medium text-emerald-700 dark:border-emerald-900/60 dark:bg-emerald-950/40 dark:text-emerald-400">
          {success}
        </div>
      )}

      <div className="mb-6 grid grid-cols-1 gap-4 sm:grid-cols-3">
        <div className="rounded-2xl bg-white p-5 shadow-sm ring-1 ring-slate-100 dark:bg-slate-900 dark:ring-slate-800">
          <div className="text-3xl font-bold text-slate-900 dark:text-slate-100">{total}</div>
          <div className="mt-1 text-xs font-medium text-slate-500 dark:text-slate-400">Shift ditampilkan</div>
        </div>
        <div className="rounded-2xl bg-white p-5 shadow-sm ring-1 ring-slate-100 dark:bg-slate-900 dark:ring-slate-800">
          <div className="text-3xl font-bold text-emerald-600 dark:text-emerald-400">{activeCount}</div>
          <div className="mt-1 text-xs font-medium text-slate-500 dark:text-slate-400">Shift aktif</div>
        </div>
        <div className="rounded-2xl bg-white p-5 shadow-sm ring-1 ring-slate-100 dark:bg-slate-900 dark:ring-slate-800">
          <div className="text-3xl font-bold text-indigo-600 dark:text-indigo-400">{crossingCount}</div>
          <div className="mt-1 text-xs font-medium text-slate-500 dark:text-slate-400">Lintas tengah malam</div>
        </div>
      </div>

      <Card>
        <CardHeader
          title="Daftar Shift"
          subtitle="Tambah, ubah, atau nonaktifkan shift kerja"
          right={
            <div className="flex flex-wrap items-center gap-3">
              <label className="flex cursor-pointer items-center gap-2 text-xs font-medium text-slate-600 dark:text-slate-300">
                <Checkbox
                  checked={showAll}
                  onCheckedChange={(checked) => setShowAll(checked === true)}
                />
                Tampilkan nonaktif
              </label>
              <Button
                type="button"
                onClick={openAdd}
                className="inline-flex items-center gap-1.5 rounded-lg bg-indigo-600 px-3.5 py-2 text-xs font-semibold text-white shadow-sm transition-colors hover:bg-indigo-700"
              >
                <Icon name="plus" className="h-4 w-4" />
                Tambah Shift
              </Button>
            </div>
          }
        />

        <div className="overflow-x-auto">
          {loading ? (
            <Spinner label="Memuat shift..." />
          ) : (
            <ShadcnTable className="w-full text-sm">
              <ShadcnTableHeader>
                <ShadcnTableRow className="border-b border-slate-100 text-left text-xs font-semibold uppercase tracking-wide text-slate-500 dark:border-slate-800 dark:text-slate-400">
                  <ShadcnTableHead className="px-6 py-3">Kode</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3">Nama</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3">Jam</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3">Lintas malam</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3 text-right">Grace</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3 text-right">Istirahat</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3">Lokasi</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3">Status</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3 text-right">Aksi</ShadcnTableHead>
                </ShadcnTableRow>
              </ShadcnTableHeader>
              <ShadcnTableBody>
                {paged.rows.map((s) => (
                  <ShadcnTableRow
                    key={s.id}
                    className="border-b border-slate-50 transition-colors hover:bg-slate-50/60 dark:border-slate-800 dark:hover:bg-slate-800/40"
                  >
                    <ShadcnTableCell className="px-6 py-3 font-mono text-xs font-semibold text-slate-900 dark:text-slate-100">
                      {s.code}
                    </ShadcnTableCell>
                    <ShadcnTableCell className="px-6 py-3 font-medium text-slate-900 dark:text-slate-100">{s.name}</ShadcnTableCell>
                    <ShadcnTableCell className="whitespace-nowrap px-6 py-3 font-mono text-xs text-slate-600 dark:text-slate-300">
                      {shiftTimeRange(s)}
                    </ShadcnTableCell>
                    <ShadcnTableCell className="px-6 py-3">
                      {s.crosses_midnight ? (
                        <Pill className="bg-indigo-100 text-indigo-700 dark:bg-indigo-500/15 dark:text-indigo-400">
                          +1 hari
                        </Pill>
                      ) : (
                        <span className="text-xs text-slate-400 dark:text-slate-500">—</span>
                      )}
                    </ShadcnTableCell>
                    <ShadcnTableCell className="px-6 py-3 text-right text-slate-600 dark:text-slate-300">{s.grace_minutes} mnt</ShadcnTableCell>
                    <ShadcnTableCell className="px-6 py-3 text-right text-slate-600 dark:text-slate-300">{s.break_minutes} mnt</ShadcnTableCell>
                    <ShadcnTableCell className="px-6 py-3 text-slate-600 dark:text-slate-300">
                      {s.location_id ? (locationName.get(s.location_id) ?? s.location_id) : "—"}
                    </ShadcnTableCell>
                    <ShadcnTableCell className="px-6 py-3">
                      <Pill
                        className={
                          s.active
                            ? "bg-emerald-100 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-400"
                            : "bg-red-100 text-red-600 dark:bg-red-500/15 dark:text-red-400"
                        }
                      >
                        <span className={`h-1.5 w-1.5 rounded-full ${s.active ? "bg-emerald-500" : "bg-red-500"}`} />
                        {s.active ? "Aktif" : "Nonaktif"}
                      </Pill>
                    </ShadcnTableCell>
                    <ShadcnTableCell className="px-6 py-3">
                      <div className="flex items-center justify-end gap-2">
                        <Button
                          type="button"
                          disabled={busyId === s.id}
                          onClick={(event) => openEdit(s, event)}
                          className="inline-flex items-center gap-1 rounded-lg border border-slate-200 px-3 py-1.5 text-xs font-semibold text-slate-600 transition-colors hover:bg-slate-50 disabled:opacity-50 dark:border-slate-700 dark:text-slate-300 dark:hover:bg-slate-800"
                        >
                          <Icon name="edit" className="h-3.5 w-3.5" />
                          Edit
                        </Button>
                        <Button
                          type="button"
                          disabled={busyId === s.id}
                          onClick={() => toggleActive(s)}
                          className={`rounded-lg px-3 py-1.5 text-xs font-semibold transition-colors disabled:opacity-50 ${
                            s.active
                              ? "border border-red-200 text-red-600 hover:bg-red-50 dark:border-red-900/60 dark:text-red-400 dark:hover:bg-red-950/40"
                              : "border border-emerald-200 text-emerald-600 hover:bg-emerald-50 dark:border-emerald-900/60 dark:text-emerald-400 dark:hover:bg-emerald-950/40"
                          }`}
                        >
                          {busyId === s.id ? "Memproses..." : s.active ? "Nonaktifkan" : "Aktifkan"}
                        </Button>
                      </div>
                    </ShadcnTableCell>
                  </ShadcnTableRow>
                ))}
                {shifts.length === 0 && (
                  <ShadcnTableRow>
                    <ShadcnTableCell colSpan={9} className="px-6 py-10 text-center text-slate-400 dark:text-slate-500">
                      <p className="text-sm font-semibold text-slate-600 dark:text-slate-300">Belum ada data shift</p>
                      <p className="mt-1 text-xs">
                        {showAll
                          ? "Tambahkan shift pertama lewat tombol \"Tambah Shift\"."
                          : "Tidak ada shift aktif. Centang \"Tampilkan nonaktif\" untuk melihat semua data."}
                      </p>
                    </ShadcnTableCell>
                  </ShadcnTableRow>
                )}
              </ShadcnTableBody>
            </ShadcnTable>
          )}
        </div>
        {!loading && <Pagination {...paged.pager} />}
      </Card>

      {/* Modal tambah/ubah shift */}
      {modal !== null && (
        <Dialog open onOpenChange={(open) => { if (!open) setModal(null); }}>
          <DialogContent finalFocus={dialogFocus.finalFocus} showCloseButton={false} className="gap-0 rounded-2xl p-0 shadow-xl sm:max-w-lg">
            <div className="max-h-[90vh] overflow-y-auto p-6">
            <div className="mb-4 flex items-center justify-between">
              <DialogTitle className="text-lg font-bold text-foreground">
                {modal === "add" ? "Tambah Shift" : "Edit Shift"}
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

            <form onSubmit={submit} noValidate className="space-y-4">
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
                <div>
                  <label htmlFor="s-code" className="mb-1.5 block text-sm font-medium text-slate-800 dark:text-slate-200">
                    Kode
                  </label>
                  <ShadcnInput
                    id="s-code"
                    required
                    value={form.code}
                    onChange={(e) => setForm({ ...form, code: e.target.value.toUpperCase() })}
                    className={inputCls}
                    placeholder="PAGI"
                    maxLength={20}
                  />
                  {fieldErrors.code ? (
                    <p className="mt-1 text-xs font-medium text-red-600 dark:text-red-400">{fieldErrors.code}</p>
                  ) : (
                    <p className="mt-1 text-[11px] text-slate-400 dark:text-slate-500">A–Z, 0–9, tanda hubung</p>
                  )}
                </div>
                <div className="sm:col-span-2">
                  <label htmlFor="s-name" className="mb-1.5 block text-sm font-medium text-slate-800 dark:text-slate-200">
                    Nama Shift
                  </label>
                  <ShadcnInput
                    id="s-name"
                    required
                    value={form.name}
                    onChange={(e) => setForm({ ...form, name: e.target.value })}
                    className={inputCls}
                    placeholder="cth: Shift Pagi"
                    maxLength={80}
                  />
                  {fieldErrors.name && (
                    <p className="mt-1 text-xs font-medium text-red-600 dark:text-red-400">{fieldErrors.name}</p>
                  )}
                </div>
              </div>

              <div className="grid grid-cols-2 gap-4">
                <div>
                  <label
                    htmlFor="s-start"
                    className="mb-1.5 block text-sm font-medium text-slate-800 dark:text-slate-200"
                  >
                    Jam Mulai
                  </label>
                  <ShadcnInput
                    id="s-start"
                    required
                    type="time"
                    value={form.start_time}
                    onChange={(e) => setForm({ ...form, start_time: e.target.value })}
                    className={inputCls}
                  />
                  {fieldErrors.start_time && (
                    <p className="mt-1 text-xs font-medium text-red-600 dark:text-red-400">{fieldErrors.start_time}</p>
                  )}
                </div>
                <div>
                  <label htmlFor="s-end" className="mb-1.5 block text-sm font-medium text-slate-800 dark:text-slate-200">
                    Jam Selesai
                  </label>
                  <ShadcnInput
                    id="s-end"
                    required
                    type="time"
                    value={form.end_time}
                    onChange={(e) => setForm({ ...form, end_time: e.target.value })}
                    className={inputCls}
                  />
                  {fieldErrors.end_time && (
                    <p className="mt-1 text-xs font-medium text-red-600 dark:text-red-400">{fieldErrors.end_time}</p>
                  )}
                </div>
              </div>

              {formCrosses && (
                <p className="rounded-lg bg-indigo-50 px-3 py-2 text-xs font-medium text-indigo-700 dark:bg-indigo-500/10 dark:text-indigo-400">
                  Jam selesai lebih awal dari jam mulai — shift ini dihitung lintas tengah malam (+1 hari).
                </p>
              )}

              <div className="grid grid-cols-2 gap-4">
                <div>
                  <label
                    htmlFor="s-grace"
                    className="mb-1.5 block text-sm font-medium text-slate-800 dark:text-slate-200"
                  >
                    Grace (menit)
                  </label>
                  <ShadcnInput
                    id="s-grace"
                    required
                    type="number"
                    min={0}
                    max={120}
                    value={form.grace_minutes}
                    onChange={(e) => setForm({ ...form, grace_minutes: e.target.value })}
                    className={inputCls}
                  />
                  {fieldErrors.grace_minutes && (
                    <p className="mt-1 text-xs font-medium text-red-600 dark:text-red-400">{fieldErrors.grace_minutes}</p>
                  )}
                </div>
                <div>
                  <label
                    htmlFor="s-break"
                    className="mb-1.5 block text-sm font-medium text-slate-800 dark:text-slate-200"
                  >
                    Istirahat (menit)
                  </label>
                  <ShadcnInput
                    id="s-break"
                    required
                    type="number"
                    min={0}
                    max={480}
                    value={form.break_minutes}
                    onChange={(e) => setForm({ ...form, break_minutes: e.target.value })}
                    className={inputCls}
                  />
                  {fieldErrors.break_minutes && (
                    <p className="mt-1 text-xs font-medium text-red-600 dark:text-red-400">{fieldErrors.break_minutes}</p>
                  )}
                </div>
              </div>

              <div>
                <label htmlFor="s-loc" className="mb-1.5 block text-sm font-medium text-slate-800 dark:text-slate-200">
                  Lokasi (opsional)
                </label>
                <Select
                  id="s-loc"
                  value={form.location_id}
                  onChange={(e) => setForm({ ...form, location_id: e.target.value })}
                  options={locationOptions}
                />
                {fieldErrors.location_id ? (
                  <p className="mt-1 text-xs font-medium text-red-600 dark:text-red-400">{fieldErrors.location_id}</p>
                ) : (
                  <p className="mt-1 text-[11px] text-slate-400 dark:text-slate-500">
                    Hanya lokasi aktif yang bisa dipilih.
                  </p>
                )}
              </div>

              <label className="flex cursor-pointer items-center gap-3">
                <Checkbox
                  checked={form.active}
                  onCheckedChange={(checked) => setForm({ ...form, active: checked === true })}
                />
                <span className="text-sm font-medium text-slate-800 dark:text-slate-200">Shift aktif</span>
              </label>

              {formError && (
                <div className="rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-sm font-medium text-red-700 dark:border-red-900/60 dark:bg-red-950/40 dark:text-red-400">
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
                  className="rounded-lg bg-indigo-600 px-4 py-2 text-sm font-semibold text-white shadow-sm transition-colors hover:bg-indigo-700 disabled:cursor-not-allowed disabled:opacity-60"
                >
                  {saving ? "Menyimpan..." : "Simpan"}
                </Button>
              </div>
            </form>
            </div>
          </DialogContent>
        </Dialog>
      )}
    </AdminShell>
  );
}
