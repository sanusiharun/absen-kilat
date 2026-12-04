"use client";

// Halaman roster (EPIC #60 S5, tiket #65): penugasan shift bulk per rentang
// tanggal. Endpoint yang dipakai (lihat backend/internal/transport/roster_handler.go):
//   GET    /admin/roster?shift_id=&user_id=&from=&to= -> { roster: [...] }
//   GET    /admin/roster/options                      -> { shifts, users }
//   POST   /admin/roster  { shift_id, user_ids[], start_date, end_date } -> 201 { assignments }
//   DELETE /admin/roster/{id}                          -> 200 { deleted }
// Aturan bentrok (dua penugasan beririsan untuk pegawai yang sama) SENGAJA
// tidak ditolak di sini: proposal shift masih menunggu keputusan owner soal
// itu (lihat backend/internal/domain/shift.go), jadi server menyimpan apa
// adanya dan UI tidak boleh berpura-pura memvalidasinya.

import { useCallback, useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { UnauthorizedError, api, clearToken, getToken } from "@/lib/api";
import AdminShell from "@/components/admin-shell";
import { Icon } from "@/components/icons";
import { Card, CardHeader, ErrorBanner, Spinner, inputCls } from "@/components/ui";
import { Pagination, usePaged } from "@/components/pagination";
import { Select } from "@/components/fields";

type Shift = { id: string; code: string; name: string };
type UserOption = { id: string; name: string };
type RosterEntry = {
  id: string;
  shift_id: string;
  shift_code: string;
  shift_name: string;
  user_id: string;
  user_name: string;
  start_date: string;
  end_date: string;
};

const EMPTY_FORM = { shift_id: "", start_date: "", end_date: "", user_ids: [] as string[] };

export default function RosterPage() {
  const router = useRouter();
  const [roster, setRoster] = useState<RosterEntry[]>([]);
  const [shifts, setShifts] = useState<Shift[]>([]);
  const [users, setUsers] = useState<UserOption[]>([]);
  const [filterShift, setFilterShift] = useState("");
  const [loading, setLoading] = useState(true);
  const [permissions, setPermissions] = useState<string[] | null>(null);
  const [optionsLoading, setOptionsLoading] = useState(false);
  const [optionsError, setOptionsError] = useState("");
  const [noShift, setNoShift] = useState(false);
  const canView = permissions?.includes("menu.roster.view") ?? false;
  const canCreate = permissions?.includes("menu.roster.create") ?? false;
  const canDelete = canView && (permissions?.includes("menu.roster.delete") ?? false);
  const [error, setError] = useState("");
  const [success, setSuccess] = useState("");

  const [modalOpen, setModalOpen] = useState(false);
  const [form, setForm] = useState(EMPTY_FORM);
  const [formError, setFormError] = useState("");
  const [saving, setSaving] = useState(false);
  const [busyId, setBusyId] = useState<string | null>(null);

  const handleAuthFailure = useCallback(
    (err: unknown) => {
      if (err instanceof UnauthorizedError) {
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

  const load = useCallback(async () => {
    if (!getToken()) {
      router.replace("/login");
      return;
    }
    setLoading(true);
    setError("");
    try {
      const d = await api<{ roster: RosterEntry[] }>("/admin/roster");
      setRoster(d.roster ?? []);
    } catch (err) {
      if (!handleAuthFailure(err)) {
        setError(err instanceof Error ? err.message : "Gagal memuat roster.");
      }
    } finally {
      setLoading(false);
    }
  }, [handleAuthFailure, router]);

  const loadPermissions = useCallback(async () => {
    if (!getToken()) {
      router.replace("/login");
      return;
    }
    try {
      const data = await api<{ role: string; permissions: string[] }>("/me/permissions");
      const allowedRole = data.role === "super_admin" || data.role === "hr";
      setPermissions(allowedRole ? data.permissions : []);
    } catch (err) {
      if (!handleAuthFailure(err)) {
        setError(err instanceof Error ? err.message : "Gagal memuat izin roster.");
      }
    }
  }, [handleAuthFailure, router]);

  const loadOptions = useCallback(async () => {
    setOptionsLoading(true);
    setOptionsError("");
    setShifts([]);
    setUsers([]);
    try {
      const data = await api<{ shifts: Shift[]; users: UserOption[] }>("/admin/roster/options");
      setShifts(data.shifts);
      setUsers(data.users);
      setNoShift(data.shifts.length === 0);
    } catch (err) {
      handleAuthFailure(err);
      setOptionsError(err instanceof Error ? err.message : "Gagal memuat pilihan penugasan.");
    } finally {
      setOptionsLoading(false);
    }
  }, [handleAuthFailure]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- memuat izin dari server.
    void loadPermissions();
  }, [loadPermissions]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- pemuatan data disengaja.
    if (canView) void load();
  }, [canView, load]);

  // Pilihan dimuat sejak awal supaya roster tanpa shift aktif langsung terlihat.
  // Endpoint ini butuh izin roster.create.
  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- pemuatan data disengaja.
    if (canCreate) void loadOptions();
  }, [canCreate, loadOptions]);

  const noShiftNotice = noShift && (
    <div className="m-4 rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-800 dark:border-amber-900/60 dark:bg-amber-950/40 dark:text-amber-300">
      Belum ada shift aktif, jadi roster belum bisa dibuat.{" "}
      {permissions?.includes("menu.shift.view") && permissions.includes("menu.shift.create") ? (
        <Link href="/shift" className="font-semibold underline">
          Buat shift dulu
        </Link>
      ) : (
        "Minta administrator membuat shift terlebih dahulu."
      )}
    </div>
  );

  const shiftOptions = useMemo(() => {
    const choices = new Map(roster.map((entry) => [
      entry.shift_id,
      { value: entry.shift_id, label: `${entry.shift_code} — ${entry.shift_name}` },
    ]));
    return [{ value: "", label: "Semua shift" }, ...choices.values()];
  }, [roster]);

  const selectedShift = shiftOptions.some((option) => option.value === filterShift) ? filterShift : "";
  const visibleRoster = selectedShift ? roster.filter((entry) => entry.shift_id === selectedShift) : roster;
  const paged = usePaged(visibleRoster, selectedShift);

  function openAssign() {
    setForm(EMPTY_FORM);
    setFormError("");
    setModalOpen(true);
    void loadOptions();
  }

  function toggleUser(id: string) {
    setForm((f) =>
      f.user_ids.includes(id) ? { ...f, user_ids: f.user_ids.filter((u) => u !== id) } : { ...f, user_ids: [...f.user_ids, id] },
    );
  }

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    if (!canCreate || optionsLoading || optionsError) return;
    setFormError("");
    if (!form.shift_id) {
      setFormError("Shift wajib dipilih.");
      return;
    }
    if (form.user_ids.length === 0) {
      setFormError("Pilih minimal satu pegawai.");
      return;
    }
    if (!form.start_date || !form.end_date) {
      setFormError("Tanggal mulai dan selesai wajib diisi.");
      return;
    }
    if (form.end_date < form.start_date) {
      setFormError("Tanggal selesai harus setelah atau sama dengan tanggal mulai.");
      return;
    }

    setSaving(true);
    try {
      await api<{ assignments: unknown[] }>("/admin/roster", {
        method: "POST",
        body: JSON.stringify(form),
      });
      setSuccess(`Roster ditambahkan untuk ${form.user_ids.length} pegawai.`);
      setModalOpen(false);
      if (canView) void load();
    } catch (err) {
      if (handleAuthFailure(err)) {
        setModalOpen(false);
        return;
      }
      setFormError(err instanceof Error ? err.message : "Gagal menyimpan roster.");
    } finally {
      setSaving(false);
    }
  }

  async function unassign(entry: RosterEntry) {
    setBusyId(entry.id);
    setError("");
    setSuccess("");
    try {
      await api<{ deleted: boolean }>(`/admin/roster/${entry.id}`, { method: "DELETE" });
      setSuccess(`Penugasan ${entry.user_name} pada ${entry.shift_code} dihapus.`);
      load();
    } catch (err) {
      if (!handleAuthFailure(err)) {
        setError(err instanceof Error ? err.message : "Gagal menghapus penugasan.");
      }
    } finally {
      setBusyId(null);
    }
  }

  return (
    <AdminShell title="Roster Pegawai" subtitle="Tugaskan shift ke pegawai per rentang tanggal">
      <ErrorBanner message={error} />
      {success && (
        <div className="mb-6 rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm font-medium text-emerald-700 dark:border-emerald-900/60 dark:bg-emerald-950/40 dark:text-emerald-400">
          {success}
        </div>
      )}

      {!permissions && !error && <Spinner label="Memuat izin roster..." />}
      {permissions && !canView && !canCreate && <ErrorBanner message="Anda tidak memiliki akses roster." />}
      {(canView || canCreate) && (
        <Card>
          <CardHeader
            title={canView ? "Daftar Roster" : "Penugasan Shift"}
            subtitle={canView ? "Penugasan shift yang aktif maupun yang sudah lewat" : undefined}
            right={
              <div className="flex flex-wrap items-center gap-3">
                {canView && (
                  <Select
                    value={selectedShift}
                    onChange={(e) => setFilterShift(e.target.value)}
                    options={shiftOptions}
                    className="w-56"
                  />
                )}
                {canCreate && (
                  <button
                    type="button"
                    onClick={openAssign}
                    className="inline-flex items-center gap-1.5 rounded-lg bg-indigo-600 px-3.5 py-2 text-xs font-semibold text-white shadow-sm transition-colors hover:bg-indigo-700"
                  >
                    <Icon name="plus" className="h-4 w-4" />
                    Tugaskan Shift
                  </button>
                )}
              </div>
            }
          />

          {noShiftNotice}

          {canView && (
            <div className="overflow-x-auto">
              {loading ? (
                <Spinner label="Memuat roster..." />
              ) : (
                <table className="w-full text-sm">
                  <thead>
                    <tr className="border-b border-slate-100 text-left text-xs font-semibold uppercase tracking-wide text-slate-500 dark:border-slate-800 dark:text-slate-400">
                      <th className="px-6 py-3">Pegawai</th>
                      <th className="px-6 py-3">Shift</th>
                      <th className="px-6 py-3">Mulai</th>
                      <th className="px-6 py-3">Selesai</th>
                      {canDelete && <th className="px-6 py-3 text-right">Aksi</th>}
                    </tr>
                  </thead>
                  <tbody>
                    {paged.rows.map((r) => (
                      <tr
                        key={r.id}
                        className="border-b border-slate-50 transition-colors hover:bg-slate-50/60 dark:border-slate-800 dark:hover:bg-slate-800/40"
                      >
                        <td className="px-6 py-3 font-medium text-slate-900 dark:text-slate-100">{r.user_name}</td>
                        <td className="px-6 py-3 font-mono text-xs text-slate-600 dark:text-slate-300">
                          {r.shift_code} — {r.shift_name}
                        </td>
                        <td className="px-6 py-3 text-slate-600 dark:text-slate-300">{r.start_date}</td>
                        <td className="px-6 py-3 text-slate-600 dark:text-slate-300">{r.end_date}</td>
                        {canDelete && (
                          <td className="px-6 py-3 text-right">
                            <button
                              type="button"
                              disabled={busyId === r.id}
                              onClick={() => unassign(r)}
                              className="rounded-lg border border-red-200 px-3 py-1.5 text-xs font-semibold text-red-600 transition-colors hover:bg-red-50 disabled:opacity-50 dark:border-red-900/60 dark:text-red-400 dark:hover:bg-red-950/40"
                            >
                              {busyId === r.id ? "Memproses..." : "Hapus"}
                            </button>
                          </td>
                        )}
                      </tr>
                    ))}
                    {visibleRoster.length === 0 && (
                      <tr>
                        <td colSpan={canDelete ? 5 : 4} className="px-6 py-10 text-center text-slate-400 dark:text-slate-500">
                          <p className="text-sm font-semibold text-slate-600 dark:text-slate-300">Belum ada penugasan roster</p>
                        </td>
                      </tr>
                    )}
                  </tbody>
                </table>
              )}
            </div>
          )}
          {canView && !loading && <Pagination {...paged.pager} />}

        </Card>
      )}

      {canCreate && modalOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center overflow-y-auto bg-slate-900/40 p-4 dark:bg-slate-950/70">
          <div className="my-auto w-full max-w-lg rounded-2xl bg-white p-6 shadow-xl dark:bg-slate-900 dark:ring-1 dark:ring-slate-800">
            <div className="mb-4 flex items-center justify-between">
              <h3 className="text-lg font-bold text-slate-900 dark:text-slate-100">Tugaskan Shift</h3>
              <button
                type="button"
                onClick={() => setModalOpen(false)}
                aria-label="Tutup"
                className="flex h-8 w-8 items-center justify-center rounded-lg text-slate-400 hover:bg-slate-100 hover:text-slate-700 dark:hover:bg-slate-800 dark:hover:text-slate-200"
              >
                <Icon name="x" className="h-4 w-4" />
              </button>
            </div>

            <form onSubmit={submit} noValidate className="space-y-4">
              {optionsLoading && <Spinner label="Memuat pilihan penugasan..." />}
              {optionsError && (
                <>
                  <ErrorBanner message={optionsError} />
                  <button type="button" onClick={loadOptions} className="text-sm font-semibold text-indigo-600">
                    Muat ulang pilihan
                  </button>
                </>
              )}
              {noShiftNotice}
              <div>
                <label htmlFor="r-shift" className="mb-1.5 block text-sm font-medium text-slate-800 dark:text-slate-200">
                  Shift
                </label>
                <Select
                  id="r-shift"
                  value={form.shift_id}
                  onChange={(e) => setForm({ ...form, shift_id: e.target.value })}
                  options={[{ value: "", label: "— Pilih shift —" }, ...shifts.map((s) => ({ value: s.id, label: `${s.code} — ${s.name}` }))]}
                />
              </div>

              <div className="grid grid-cols-2 gap-4">
                <div>
                  <label htmlFor="r-start" className="mb-1.5 block text-sm font-medium text-slate-800 dark:text-slate-200">
                    Tanggal Mulai
                  </label>
                  <input
                    id="r-start"
                    required
                    type="date"
                    value={form.start_date}
                    onChange={(e) => setForm({ ...form, start_date: e.target.value })}
                    className={inputCls}
                  />
                </div>
                <div>
                  <label htmlFor="r-end" className="mb-1.5 block text-sm font-medium text-slate-800 dark:text-slate-200">
                    Tanggal Selesai
                  </label>
                  <input
                    id="r-end"
                    required
                    type="date"
                    value={form.end_date}
                    onChange={(e) => setForm({ ...form, end_date: e.target.value })}
                    className={inputCls}
                  />
                </div>
              </div>

              <div>
                <span className="mb-1.5 block text-sm font-medium text-slate-800 dark:text-slate-200">
                  Pegawai ({form.user_ids.length} dipilih)
                </span>
                <div className="max-h-56 space-y-1 overflow-y-auto rounded-lg border border-slate-200 p-2 dark:border-slate-700">
                  {!optionsLoading && !optionsError && users.length === 0 && (
                    <p className="px-2 py-1 text-xs text-slate-400 dark:text-slate-500">Tidak ada pegawai aktif.</p>
                  )}
                  {users.map((u) => (
                    <label
                      key={u.id}
                      className="flex cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 text-sm text-slate-700 hover:bg-slate-50 dark:text-slate-200 dark:hover:bg-slate-800"
                    >
                      <input
                        type="checkbox"
                        checked={form.user_ids.includes(u.id)}
                        onChange={() => toggleUser(u.id)}
                        className="h-4 w-4 rounded accent-indigo-600"
                      />
                      {u.name}
                    </label>
                  ))}
                </div>
              </div>

              {formError && (
                <div className="rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-sm font-medium text-red-700 dark:border-red-900/60 dark:bg-red-950/40 dark:text-red-400">
                  {formError}
                </div>
              )}

              <div className="flex justify-end gap-2 pt-2">
                <button
                  type="button"
                  onClick={() => setModalOpen(false)}
                  className="rounded-lg border border-slate-300 px-4 py-2 text-sm font-medium text-slate-600 hover:bg-slate-50 dark:border-slate-700 dark:text-slate-300 dark:hover:bg-slate-800"
                >
                  Batal
                </button>
                <button
                  type="submit"
                  disabled={saving || optionsLoading || !!optionsError}
                  className="rounded-lg bg-indigo-600 px-4 py-2 text-sm font-semibold text-white shadow-sm transition-colors hover:bg-indigo-700 disabled:cursor-not-allowed disabled:opacity-60"
                >
                  {saving ? "Menyimpan..." : "Simpan"}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </AdminShell>
  );
}
