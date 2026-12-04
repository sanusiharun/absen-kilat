"use client";

// Pengumuman / berita perusahaan (issue #11), tampil di home aplikasi mobile.

import { useCallback, useEffect, useState } from "react";
import { api } from "@/lib/api";
import { Card, CardHeader, ErrorBanner, inputCls } from "@/components/ui";
import { Pagination, usePaged } from "@/components/pagination";

type Banner = { id: string; title: string; body: string; active: boolean };

const EMPTY = { id: "", title: "", body: "" };
const btnCls =
  "rounded-lg border border-slate-200 px-3 py-1.5 text-xs font-semibold text-slate-600 hover:bg-slate-50 disabled:opacity-50 dark:border-slate-700 dark:text-slate-300 dark:hover:bg-slate-800";

export default function BannerCard() {
  const [banners, setBanners] = useState<Banner[]>([]);
  const [form, setForm] = useState(EMPTY);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const paged = usePaged(banners);

  const load = useCallback(async () => {
    try {
      const d = await api<{ banners: Banner[] }>("/admin/banners");
      setBanners(d.banners);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal memuat pengumuman");
    }
  }, []);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- pemuatan data disengaja saat komponen tampil.
    load();
  }, [load]);

  async function send(path: string, method: string, body?: object) {
    setBusy(true);
    setError("");
    try {
      await api(path, { method, body: body && JSON.stringify(body) });
      await load();
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal menyimpan pengumuman");
      return false;
    } finally {
      setBusy(false);
    }
  }

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    const ok = await send(
      form.id ? `/admin/banners/${form.id}` : "/admin/banners",
      form.id ? "PATCH" : "POST",
      { title: form.title, body: form.body },
    );
    if (ok) setForm(EMPTY);
  }

  return (
    <Card className="mt-6 max-w-2xl">
      <CardHeader title="Pengumuman & Berita" subtitle="Yang aktif tampil di beranda aplikasi mobile" />
      <div className="p-6">
        <ErrorBanner message={error} />
        <form onSubmit={submit} className="space-y-3">
          <input
            aria-label="Judul pengumuman"
            placeholder="Judul"
            required
            maxLength={120}
            value={form.title}
            onChange={(e) => setForm({ ...form, title: e.target.value })}
            className={inputCls}
          />
          <textarea
            aria-label="Isi pengumuman"
            placeholder="Isi pengumuman"
            required
            maxLength={2000}
            rows={3}
            value={form.body}
            onChange={(e) => setForm({ ...form, body: e.target.value })}
            className={inputCls}
          />
          <div className="flex justify-end gap-2">
            {form.id && (
              <button type="button" onClick={() => setForm(EMPTY)} className={btnCls}>
                Batal
              </button>
            )}
            <button
              type="submit"
              disabled={busy}
              className="rounded-lg bg-indigo-600 px-4 py-2 text-xs font-semibold text-white hover:bg-indigo-700 disabled:opacity-60"
            >
              {form.id ? "Simpan Perubahan" : "Tambah Pengumuman"}
            </button>
          </div>
        </form>

        <ul className="mt-4 divide-y divide-slate-100 dark:divide-slate-800">
          {paged.rows.map((b) => (
            <li key={b.id} className="py-3">
              <p className="text-sm font-semibold break-words text-slate-900 dark:text-slate-100">
                {b.title}
                {!b.active && <span className="ml-2 text-xs font-medium text-slate-400">(nonaktif)</span>}
              </p>
              <p className="text-xs break-words whitespace-pre-line text-slate-500 dark:text-slate-400">{b.body}</p>
              <div className="mt-2 flex gap-2">
                <button type="button" disabled={busy} onClick={() => setForm(b)} className={btnCls}>
                  Edit
                </button>
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => send(`/admin/banners/${b.id}`, "PATCH", { active: !b.active })}
                  className={btnCls}
                >
                  {b.active ? "Nonaktifkan" : "Aktifkan"}
                </button>
                <button
                  type="button"
                  disabled={busy}
                  onClick={async () => {
                    if (!window.confirm(`Hapus pengumuman "${b.title}"?`)) return;
                    if ((await send(`/admin/banners/${b.id}`, "DELETE")) && form.id === b.id) setForm(EMPTY);
                  }}
                  className={btnCls}
                >
                  Hapus
                </button>
              </div>
            </li>
          ))}
        </ul>
        <Pagination {...paged.pager} />
      </div>
    </Card>
  );
}
