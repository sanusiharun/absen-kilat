"use client";

// Pengumuman / berita perusahaan (issue #11), tampil di home aplikasi mobile.

import { useCallback, useEffect, useState } from "react";
import { api } from "@/lib/api";
import { Card, CardHeader, ErrorBanner } from "@/components/ui";
import { Button } from "@/components/ui/button";
import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from "@/components/ui/alert-dialog";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { Pagination, usePaged } from "@/components/pagination";
import { useDialogReturnFocus } from "@/components/use-dialog-return-focus";

type Banner = { id: string; title: string; body: string; active: boolean };

const EMPTY = { id: "", title: "", body: "" };
export default function BannerCard() {
  const [banners, setBanners] = useState<Banner[]>([]);
  const [form, setForm] = useState(EMPTY);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [pendingDelete, setPendingDelete] = useState<Banner | null>(null);
  const dialogFocus = useDialogReturnFocus();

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

  async function confirmDelete() {
    if (!pendingDelete) return;
    const target = pendingDelete;
    const ok = await send(`/admin/banners/${target.id}`, "DELETE");
    setPendingDelete(null);
    if (ok && form.id === target.id) setForm(EMPTY);
  }

  return (
    <Card className="mt-6 max-w-2xl">
      <CardHeader title="Pengumuman & Berita" subtitle="Yang aktif tampil di beranda aplikasi mobile" />
      <div className="p-6">
        <ErrorBanner message={error} />
        <form onSubmit={submit} className="space-y-3">
          <Input
            aria-label="Judul pengumuman"
            placeholder="Judul"
            required
            maxLength={120}
            value={form.title}
            onChange={(e) => setForm({ ...form, title: e.target.value })}
          />
          <Textarea
            aria-label="Isi pengumuman"
            placeholder="Isi pengumuman"
            required
            maxLength={2000}
            rows={3}
            value={form.body}
            onChange={(e) => setForm({ ...form, body: e.target.value })}
            className="min-h-24 resize-y"
          />
          <div className="flex justify-end gap-2">
            {form.id && (
              <Button type="button" onClick={() => setForm(EMPTY)} variant="outline" size="sm">
                Batal
              </Button>
            )}
            <Button type="submit" disabled={busy} size="sm" className="font-semibold">
              {form.id ? "Simpan Perubahan" : "Tambah Pengumuman"}
            </Button>
          </div>
        </form>

        <ul className="mt-4 divide-y divide-border">
          {paged.rows.map((b) => (
            <li key={b.id} className="py-3">
              <p className="text-sm font-semibold break-words text-foreground">
                {b.title}
                {!b.active && <span className="ml-2 text-xs font-medium text-muted-foreground">(nonaktif)</span>}
              </p>
              <p className="text-xs break-words whitespace-pre-line text-muted-foreground">{b.body}</p>
              <div className="mt-2 flex gap-2">
                <Button type="button" disabled={busy} onClick={() => setForm(b)} variant="outline" size="sm">
                  Edit
                </Button>
                <Button
                  type="button"
                  disabled={busy}
                  onClick={() => send(`/admin/banners/${b.id}`, "PATCH", { active: !b.active })}
                  variant="outline"
                  size="sm"
                >
                  {b.active ? "Nonaktifkan" : "Aktifkan"}
                </Button>
                <Button
                  type="button"
                  disabled={busy}
                  variant="destructive"
                  size="sm"
                  onClick={(event) => { dialogFocus.rememberTrigger(event); setPendingDelete(b); }}
                >
                  Hapus
                </Button>
              </div>
            </li>
          ))}
        </ul>
        <Pagination {...paged.pager} />
      </div>
      <AlertDialog
        open={pendingDelete !== null}
        onOpenChange={(open) => { if (!open) setPendingDelete(null); }}
      >
        <AlertDialogContent finalFocus={dialogFocus.finalFocus}>
          <AlertDialogHeader>
            <AlertDialogTitle>Hapus pengumuman?</AlertDialogTitle>
            <AlertDialogDescription>
              {pendingDelete
                ? `Pengumuman “${pendingDelete.title}” akan dihapus. Tindakan ini tidak dapat dibatalkan.`
                : "Tindakan ini tidak dapat dibatalkan."}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={busy}>Batal</AlertDialogCancel>
            <AlertDialogAction variant="destructive" disabled={busy} onClick={() => void confirmDelete()}>
              {busy ? "Menghapus..." : "Hapus"}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </Card>
  );
}
