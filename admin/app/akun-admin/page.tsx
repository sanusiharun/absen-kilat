"use client";

import { Button } from "@/components/ui/button";
import { Input as ShadcnInput } from "@/components/ui/input";

import { useCallback, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { api, clearToken, getToken } from "@/lib/api";
import AdminShell, { type Me } from "@/components/admin-shell";
import { Icon } from "@/components/icons";
import { Avatar, Card, CardHeader, ErrorBanner, Pill, Spinner } from "@/components/ui";

export default function AkunAdminPage() {
  const router = useRouter();
  const [me, setMe] = useState<Me | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  // Password form
  const [currentPassword, setCurrentPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [pwError, setPwError] = useState("");
  const [pwSuccess, setPwSuccess] = useState("");
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    if (!getToken()) {
      router.replace("/login");
      return;
    }
    setLoading(true);
    setError("");
    try {
      setMe(await api<Me>("/me"));
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal memuat profil");
      if (err instanceof Error && err.message.includes("401")) {
        clearToken();
        router.replace("/login");
      }
    } finally {
      setLoading(false);
    }
  }, [router]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- pemuatan data disengaja: effect memanggil loader yang menyalakan state loading.
    load();
  }, [load]);

  async function changePassword(e: React.FormEvent) {
    e.preventDefault();
    setPwError("");
    setPwSuccess("");
    if (newPassword.length < 8) {
      setPwError("Kata sandi baru minimal 8 karakter");
      return;
    }
    if (newPassword !== confirmPassword) {
      setPwError("Konfirmasi kata sandi tidak cocok");
      return;
    }
    setSaving(true);
    try {
      await api("/me/password", {
        method: "POST",
        body: JSON.stringify({ current_password: currentPassword, new_password: newPassword }),
      });
      setCurrentPassword("");
      setNewPassword("");
      setConfirmPassword("");
      setPwSuccess("Kata sandi berhasil diubah");
    } catch (err) {
      setPwError(err instanceof Error ? err.message : "Gagal mengubah kata sandi");
    } finally {
      setSaving(false);
    }
  }

  const logout = () => {
    clearToken();
    router.replace("/login");
  };

  return (
    <AdminShell title="Profil" subtitle="Profil dan pengaturan keamanan akun">
      <ErrorBanner message={error} />

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-2">
        {/* Profile */}
        <Card>
          <CardHeader title="Profil" subtitle="Informasi akun admin" />
          {loading ? (
            <Spinner />
          ) : (
            <div className="p-6">
              <div className="mb-6 flex items-center gap-4">
                <Avatar name={me?.name || "Admin"} src={me?.avatar_url} size="h-16 w-16 text-xl" />
                <div>
                  <div className="text-lg font-bold text-foreground ">{me?.name || "—"}</div>
                  <div className="text-sm text-muted-foreground ">{me?.email || "—"}</div>
                  <div className="mt-1.5 flex items-center gap-2">
                    <Pill className="bg-accent text-primary  ">
                      {me?.role === "admin" ? "Admin" : me?.role || "—"}
                    </Pill>
                    <Pill
                      className={
                        me?.is_active
                          ? "bg-success/10 text-success  "
                          : "bg-destructive/10 text-destructive  "
                      }
                    >
                      {me?.is_active ? "Aktif" : "Nonaktif"}
                    </Pill>
                  </div>
                </div>
              </div>

              <dl className="space-y-3 text-sm">
                <div className="flex items-center justify-between rounded-lg bg-muted px-4 py-3 ">
                  <dt className="text-muted-foreground ">Email terverifikasi</dt>
                  <dd className="font-medium text-foreground ">
                    {me?.is_email_verified ? "Ya" : "Belum"}
                  </dd>
                </div>
                <div className="flex items-center justify-between rounded-lg bg-muted px-4 py-3 ">
                  <dt className="text-muted-foreground ">Notifikasi</dt>
                  <dd className="font-medium text-foreground ">
                    {me?.notification_enabled ? "Aktif" : "Nonaktif"}
                  </dd>
                </div>
              </dl>

              <Button variant="outline"
                type="button"
                onClick={logout}
                className="mt-6 inline-flex w-full items-center justify-center gap-2 rounded-lg border border-destructive/30 bg-card px-4 py-2.5 text-sm font-semibold text-destructive transition-colors hover:bg-destructive/10    "
              >
                <Icon name="logout" className="h-4 w-4" />
                Keluar dari Dashboard
              </Button>
            </div>
          )}
        </Card>

        {/* Change password */}
        <Card>
          <CardHeader title="Ganti Kata Sandi" subtitle="Perbarui kata sandi login admin" />
          <form onSubmit={changePassword} className="space-y-4 p-6">
            <div>
              <label htmlFor="pw-current" className="mb-1.5 block text-sm font-medium text-foreground ">
                Kata Sandi Saat Ini
              </label>
              <div className="relative">
                <Icon
                  name="lock"
                  className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground"
                />
                <ShadcnInput
                  id="pw-current"
                  type="password"
                  required
                  value={currentPassword}
                  onChange={(e) => setCurrentPassword(e.target.value)}
                  autoComplete="current-password"
                  className="pl-9"
                  placeholder="••••••••"
                />
              </div>
            </div>
            <div>
              <label htmlFor="pw-new" className="mb-1.5 block text-sm font-medium text-foreground ">
                Kata Sandi Baru
              </label>
              <div className="relative">
                <Icon
                  name="key"
                  className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground"
                />
                <ShadcnInput
                  id="pw-new"
                  type="password"
                  required
                  minLength={8}
                  value={newPassword}
                  onChange={(e) => setNewPassword(e.target.value)}
                  autoComplete="new-password"
                  className="pl-9"
                  placeholder="Minimal 8 karakter"
                />
              </div>
            </div>
            <div>
              <label htmlFor="pw-confirm" className="mb-1.5 block text-sm font-medium text-foreground ">
                Konfirmasi Kata Sandi Baru
              </label>
              <div className="relative">
                <Icon
                  name="key"
                  className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground"
                />
                <ShadcnInput
                  id="pw-confirm"
                  type="password"
                  required
                  value={confirmPassword}
                  onChange={(e) => setConfirmPassword(e.target.value)}
                  autoComplete="new-password"
                  className="pl-9"
                  placeholder="Ulangi kata sandi baru"
                />
              </div>
            </div>

            {pwError && (
              <div className="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-sm font-medium text-destructive   ">
                {pwError}
              </div>
            )}
            {pwSuccess && (
              <div className="rounded-lg border border-success/30 bg-success/10 px-3 py-2 text-sm font-medium text-success   ">
                {pwSuccess}
              </div>
            )}

            <Button
              type="submit"
              disabled={saving}
              className="w-full rounded-lg bg-primary py-2.5 text-sm font-semibold text-white shadow-sm transition-colors hover:bg-primary/90 disabled:cursor-not-allowed disabled:opacity-60"
            >
              {saving ? "Menyimpan..." : "Simpan Kata Sandi"}
            </Button>
          </form>
        </Card>
      </div>
    </AdminShell>
  );
}
