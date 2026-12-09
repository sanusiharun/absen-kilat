"use client";

/* Editor akses menu per user.
 *
 * Model yang dipakai (lihat internal/authz): template role + override per user.
 * Tiap aksi punya tiga status: IKUT ROLE (inherit), IZINKAN (allow), TOLAK (deny).
 * Deny selalu menang. "Akses efektif" dihitung di klien HANYA untuk tampilan —
 * backend tetap yang menentukan (GET/PATCH /admin/users/{id}/permissions).
 */
import { useCallback, useEffect, useMemo, useState } from "react";

import { Icon } from "@/components/icons";
import { Button, Spinner } from "@/components/ui";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { api } from "@/lib/api";

type Item = {
  permission: string;
  menu_key: string;
  menu_label: string;
  action: string;
  role_granted: boolean;
  override: string; // "" | "allow" | "deny"
  effective: boolean;
};

type Access = {
  user_id: string;
  name: string;
  email: string;
  role: string;
  items: Item[];
  permissions: string[];
};

const ACTION_LABEL: Record<string, string> = {
  view: "Lihat",
  create: "Tambah",
  update: "Ubah",
  delete: "Hapus",
  export: "Unduh",
  approve: "Setujui",
  override: "Override",
};

const ROLE_LABEL: Record<string, string> = {
  super_admin: "Super Admin",
  hr: "HR",
  supervisor: "Supervisor",
  employee: "Karyawan",
};

export default function MenuAccessModal({
  userId,
  onClose,
  finalFocus,
}: {
  userId: string;
  onClose: () => void;
  finalFocus: () => HTMLElement | null;
}) {
  const [access, setAccess] = useState<Access | null>(null);
  const [draft, setDraft] = useState<Record<string, string>>({});
  const [original, setOriginal] = useState<Record<string, string>>({});
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const d = await api<{ access: Access }>(`/admin/users/${userId}/permissions`);
      setAccess(d.access);
      const map: Record<string, string> = {};
      d.access.items.forEach((it) => {
        map[it.permission] = it.override;
      });
      setOriginal(map);
      setDraft(map);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Gagal memuat akses");
    } finally {
      setLoading(false);
    }
  }, [userId]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- pemuatan data disengaja: effect memanggil loader yang menyalakan state (pola sama dengan PR #22).
    load();
  }, [load]);

  const menus = useMemo(() => {
    if (!access) return [];
    const groups = new Map<string, { key: string; label: string; items: Item[] }>();
    access.items.forEach((it) => {
      const g = groups.get(it.menu_key) ?? { key: it.menu_key, label: it.menu_label, items: [] };
      g.items.push(it);
      groups.set(it.menu_key, g);
    });
    return [...groups.values()];
  }, [access]);

  const effectiveCount = useMemo(() => {
    if (!access) return 0;
    return access.items.filter((it) => {
      const ov = draft[it.permission] ?? "";
      if (ov === "deny") return false;
      if (ov === "allow") return true;
      return it.role_granted;
    }).length;
  }, [access, draft]);

  const changed = useMemo(
    () => Object.keys(draft).filter((k) => (draft[k] ?? "") !== (original[k] ?? "")),
    [draft, original]
  );

  const setEffect = (permission: string, effect: string) => {
    setNotice("");
    setDraft((prev) => ({ ...prev, [permission]: effect }));
  };

  const resetMenu = (items: Item[]) => {
    setNotice("");
    setDraft((prev) => {
      const next = { ...prev };
      items.forEach((it) => {
        next[it.permission] = "";
      });
      return next;
    });
  };

  const save = async () => {
    setSaving(true);
    setError("");
    setNotice("");
    try {
      const changes = changed.map((p) => ({ permission: p, effect: draft[p] ?? "" }));
      const d = await api<{ access: Access }>(`/admin/users/${userId}/permissions`, {
        method: "PATCH",
        body: JSON.stringify({ changes }),
      });
      setAccess(d.access);
      const map: Record<string, string> = {};
      d.access.items.forEach((it) => {
        map[it.permission] = it.override;
      });
      setOriginal(map);
      setDraft(map);
      setNotice("Akses menu tersimpan.");
    } catch (e) {
      setError(e instanceof Error ? e.message : "Gagal menyimpan akses");
    } finally {
      setSaving(false);
    }
  };

  return (
    <Dialog open onOpenChange={(open) => { if (!open) onClose(); }}>
      <DialogContent
        finalFocus={finalFocus}
        className="flex max-h-[90vh] max-w-3xl flex-col gap-0 p-0 sm:max-w-3xl"
        showCloseButton={false}
      >
        <DialogHeader className="flex-row items-start justify-between gap-4 border-b border-border px-6 py-5">
          <div>
            <DialogTitle className="text-lg font-bold text-foreground">Akses Menu</DialogTitle>
            <DialogDescription className="mt-1 text-sm text-muted-foreground">
              {access ? `${access.name || access.email} · role ${ROLE_LABEL[access.role] ?? access.role}` : "Memuat…"}
            </DialogDescription>
          </div>
          <Button type="button" onClick={onClose} variant="ghost" size="icon" aria-label="Tutup">
            <Icon name="x" className="h-5 w-5" />
          </Button>
        </DialogHeader>

        <div className="min-h-0 flex-1 overflow-y-auto px-6 py-5">
          {loading ? (
            <div className="flex items-center gap-3 py-10 text-sm text-muted-foreground">
              <Spinner /> Memuat akses…
            </div>
          ) : (
            <>
              <div className="mb-4 flex flex-wrap items-center gap-3 rounded-xl bg-slate-50 px-4 py-3 text-sm dark:bg-slate-800/60">
                <span className="font-semibold text-foreground">
                  Akses efektif: {effectiveCount} izin
                </span>
                <span className="text-muted-foreground">
                  {changed.length > 0 ? `${changed.length} perubahan belum disimpan` : "Belum ada perubahan"}
                </span>
              </div>

              {error && (
                <div className="mb-4 rounded-xl border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700 dark:border-red-900/60 dark:bg-red-950/40 dark:text-red-400">
                  {error}
                </div>
              )}
              {notice && (
                <div className="mb-4 rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-700 dark:border-emerald-900/60 dark:bg-emerald-950/40 dark:text-emerald-400">
                  {notice}
                </div>
              )}

              <div className="space-y-3">
                {menus.map((menu) => (
                  <div
                    key={menu.key}
                    className="rounded-xl border border-slate-200 px-4 py-3 dark:border-slate-700"
                  >
                    <div className="flex items-center justify-between gap-3">
                      <div className="flex items-center gap-2">
                        <span className="text-sm font-semibold text-foreground">
                          {menu.label}
                        </span>
                        <span className="rounded-full bg-slate-100 px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wide text-slate-500 dark:bg-slate-800 dark:text-slate-400">
                          {menu.key}
                        </span>
                      </div>
                      <Button type="button" onClick={() => resetMenu(menu.items)} variant="link" size="xs">
                        Kembalikan ke role
                      </Button>
                    </div>

                    <div className="mt-3 space-y-2">
                      {menu.items.map((it) => {
                        const ov = draft[it.permission] ?? "";
                        const isDeny = ov === "deny";
                        const effective = isDeny ? false : ov === "allow" ? true : it.role_granted;
                        return (
                          <div
                            key={it.permission}
                            className="flex flex-wrap items-center justify-between gap-2 rounded-lg bg-slate-50/70 px-3 py-2 dark:bg-slate-800/40"
                          >
                            <div className="flex items-center gap-2 text-sm">
                              <span
                                className={`inline-flex h-5 w-5 items-center justify-center rounded-full text-[11px] font-bold ${
                                  effective
                                    ? "bg-emerald-100 text-emerald-700 dark:bg-emerald-500/20 dark:text-emerald-400"
                                    : "bg-slate-200 text-slate-500 dark:bg-slate-700 dark:text-slate-400"
                                }`}
                              >
                                {effective ? "✓" : "–"}
                              </span>
                              <span className="font-medium text-foreground">
                                {ACTION_LABEL[it.action] ?? it.action}
                              </span>
                              {ov !== "" && (
                                <span
                                  className={`rounded-full px-2 py-0.5 text-[10px] font-bold uppercase ${
                                    ov === "deny"
                                      ? "bg-red-100 text-red-700 dark:bg-red-500/20 dark:text-red-400"
                                      : "bg-indigo-100 text-indigo-700 dark:bg-indigo-500/20 dark:text-indigo-300"
                                  }`}
                                >
                                  override {ov}
                                </span>
                              )}
                              {ov === "" && (
                                <span className="text-[11px] text-slate-400 dark:text-slate-500">
                                  {it.role_granted ? "dari role" : "tidak diberikan role"}
                                </span>
                              )}
                            </div>

                            <div className="flex items-center gap-1">
                              {[
                                { key: "", label: "Ikut role" },
                                { key: "allow", label: "Izinkan" },
                                { key: "deny", label: "Tolak" },
                              ].map((opt) => {
                                const active = ov === opt.key;
                                return (
                                  <Button
                                    key={opt.key}
                                    type="button"
                                    size="xs"
                                    variant={
                                      active
                                        ? opt.key === "deny"
                                          ? "destructive"
                                          : opt.key === "allow"
                                            ? "default"
                                            : "secondary"
                                        : "outline"
                                    }
                                    onClick={() => setEffect(it.permission, opt.key)}
                                  >
                                    {opt.label}
                                  </Button>
                                );
                              })}
                            </div>
                          </div>
                        );
                      })}
                    </div>
                  </div>
                ))}
              </div>
            </>
          )}
        </div>

        <DialogFooter className="m-0 flex-row justify-end gap-2 border-border bg-background px-6 py-4">
          <Button type="button" onClick={onClose} variant="outline">
            Tutup
          </Button>
          <Button type="button" disabled={saving || changed.length === 0} onClick={save}>
            {saving ? "Menyimpan…" : "Simpan akses"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
